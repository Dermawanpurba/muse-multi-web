package browser

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"muse-multi-web/internal/db"
	"muse-multi-web/internal/models"
)

const (
	interactiveDisplay  = ":99"
	interactiveVNCPort  = 5900
	interactiveCDPPort  = 9222
	headlessSyncCDPPort = 9223
)

var safeAccountIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Manager orchestrates isolated Chromium profiles, Xvfb+x11vnc display, noVNC streaming, and CDP sync.
type Manager struct {
	store         *db.Store
	dataDir       string
	chromiumBin   string
	novncDir      string
	xvfbAvailable bool
	vncAvailable  bool

	mu             sync.Mutex
	xvfbCmd        *exec.Cmd
	openboxCmd     *exec.Cmd
	vncCmd         *exec.Cmd
	browserCmd     *exec.Cmd
	cdpClient      *CDPClient
	activeAccount  string
	activeLabel    string
	activeSinceMs  int64
	lastActivityAt time.Time
	lastError      string
	viewportMode   string

	promptMu       sync.Mutex
	syncMu         sync.Mutex
	headlessSyncOn bool
	syncNotifyMu   sync.Mutex
	syncWaiters    map[string]chan string
}

// NewManager detects local Chromium / noVNC binaries and initializes profile storage.
func NewManager(store *db.Store, dataDir string) *Manager {
	profilesRoot := filepath.Join(dataDir, "profiles")
	_ = os.MkdirAll(profilesRoot, 0o750)

	chromiumBin := detectBinary(os.Getenv("CHROMIUM_BIN"), []string{"chromium", "chromium-browser", "google-chrome"})
	xvfbBin, _ := exec.LookPath("Xvfb")

	novncDir := strings.TrimSpace(os.Getenv("NOVNC_DIR"))
	if novncDir == "" {
		novncDir = "/usr/share/novnc"
	}

	m := &Manager{
		store:         store,
		dataDir:       dataDir,
		chromiumBin:   chromiumBin,
		novncDir:      novncDir,
		xvfbAvailable: xvfbBin != "",
		viewportMode:  "desktop",
		syncWaiters:   make(map[string]chan string),
	}
	m.vncAvailable = m.hasVNCStack()
	return m
}

func (m *Manager) hasVNCStack() bool {
	xvfbBin, _ := exec.LookPath("Xvfb")
	x11vncBin, _ := exec.LookPath("x11vnc")
	st, err := os.Stat(filepath.Join(m.novncDir, "vnc.html"))
	return m.chromiumBin != "" && xvfbBin != "" && x11vncBin != "" && err == nil && !st.IsDir()
}

// NoVNCDir returns the resolved directory containing noVNC static files.
func (m *Manager) NoVNCDir() string {
	return m.novncDir
}

// Capabilities reports current Remote Browser & noVNC readiness and active profile status.
func (m *Manager) Capabilities() models.BrowserStatus {
	vncOK := m.hasVNCStack()
	m.mu.Lock()
	activeID := m.activeAccount
	activeLabel := m.activeLabel
	activeSince := m.activeSinceMs
	isSyncing := m.headlessSyncOn
	vpMode := m.viewportMode
	m.mu.Unlock()

	return models.BrowserStatus{
		Available:          m.chromiumBin != "",
		VNCAvailable:       vncOK,
		ActiveAccountID:    activeID,
		ActiveAccountLabel: activeLabel,
		ActiveSinceEpochMs: activeSince,
		HeadlessSyncing:    isSyncing,
		TotalProfileBytes:  m.TotalProfilesBytes(),
		ViewportMode:       vpMode,
	}
}

// DebugStatus returns detailed runtime diagnostics for Xvfb, x11vnc, Chromium, and CDP.
func (m *Manager) DebugStatus(ctx context.Context) models.WorkspaceDebugStatus {
	m.mu.Lock()
	xvfbUp := m.xvfbCmd != nil && m.xvfbCmd.Process != nil
	vncUp := m.vncCmd != nil && m.vncCmd.Process != nil
	browserUp := m.browserCmd != nil && m.browserCmd.Process != nil
	cdpUp := m.cdpClient != nil
	lastErr := m.lastError
	activeID := m.activeAccount
	vpMode := m.viewportMode
	m.mu.Unlock()

	out := models.WorkspaceDebugStatus{
		ActiveAccountID: activeID,
		XvfbRunning:     xvfbUp,
		VNCRunning:      vncUp,
		VNCPortOpen:     isLocalPortOpen(interactiveVNCPort),
		ChromiumRunning: browserUp,
		CDPConnected:    cdpUp,
		ViewportMode:    vpMode,
		LastError:       lastErr,
	}

	if browserUp {
		tCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		if info, err := GetPageTargetInfo(tCtx, interactiveCDPPort); err == nil && info != nil {
			out.CurrentURL = info.URL
			out.PageTitle = info.Title
		}
		cancel()
	}
	return out
}

// TouchActivity refreshes the idle timer whenever the user interacts via VNC or API.
func (m *Manager) TouchActivity() {
	m.mu.Lock()
	if m.activeAccount != "" {
		m.lastActivityAt = time.Now()
	}
	m.mu.Unlock()
}

// ProfileDir validates accountID strictly to prevent path traversal and returns its profile path.
func (m *Manager) ProfileDir(accountID string) (string, error) {
	if !safeAccountIDRe.MatchString(accountID) {
		return "", errors.New("invalid account id for profile directory")
	}
	base := filepath.Join(m.dataDir, "profiles")
	target := filepath.Join(base, accountID)
	absBase, err := filepath.Abs(base)
	if err != nil {
		return "", err
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(absTarget, absBase+string(filepath.Separator)) {
		return "", errors.New("profile path escapes base directory")
	}
	return target, nil
}

// HasProfileData checks whether Chromium has stored session state (Cookies / Local Storage) for accountID.
func (m *Manager) HasProfileData(accountID string) bool {
	dir, err := m.ProfileDir(accountID)
	if err != nil {
		return false
	}
	for _, marker := range []string{
		filepath.Join(dir, "Default", "Cookies"),
		filepath.Join(dir, "Default", "Network", "Cookies"),
		filepath.Join(dir, "Default", "Local Storage"),
		filepath.Join(dir, "Local State"),
	} {
		if _, err := os.Stat(marker); err == nil {
			return true
		}
	}
	return false
}

// ProfileSizeBytes returns disk usage in bytes for an account's Chromium profile folder.
func (m *Manager) ProfileSizeBytes(accountID string) int64 {
	dir, err := m.ProfileDir(accountID)
	if err != nil {
		return 0
	}
	return dirSizeBytes(dir)
}

// TotalProfilesBytes sums disk usage of all profile folders under <DATA_DIR>/profiles.
func (m *Manager) TotalProfilesBytes() int64 {
	return dirSizeBytes(filepath.Join(m.dataDir, "profiles"))
}

// DeleteProfileDir removes an account's Chromium profile folder (stopping active workspace first if matched).
func (m *Manager) DeleteProfileDir(accountID string) error {
	m.mu.Lock()
	isCurrent := m.activeAccount == accountID
	m.mu.Unlock()
	if isCurrent {
		m.StopWorkspace()
	}
	dir, err := m.ProfileDir(accountID)
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

// IsWarm reports whether accountID is currently loaded in the active interactive Chromium process.
func (m *Manager) IsWarm(accountID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.activeAccount == accountID && m.browserCmd != nil
}

// SetViewportMode switches between "desktop" and "iphone13" (390x844 mobile emulation) in active Chromium.
func (m *Manager) SetViewportMode(ctx context.Context, mode string) error {
	normalized := "desktop"
	if strings.EqualFold(strings.TrimSpace(mode), "iphone13") {
		normalized = "iphone13"
	}
	m.mu.Lock()
	m.viewportMode = normalized
	cdp := m.cdpClient
	if m.activeAccount != "" {
		m.lastActivityAt = time.Now()
	}
	m.mu.Unlock()

	if cdp != nil {
		return cdp.SetMobileViewport(ctx, normalized == "iphone13")
	}
	return nil
}

// OpenWorkspace starts or switches the single interactive Chromium instance to the given account profile.
func (m *Manager) OpenWorkspace(ctx context.Context, account models.AccountRecord, viewportMode ...string) error {
	if !m.hasVNCStack() {
		return errors.New("remote browser Chromium + noVNC tidak tersedia di host lokal ini")
	}
	profileDir, err := m.ProfileDir(account.ID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(profileDir, 0o750); err != nil {
		return fmt.Errorf("create profile dir: %w", err)
	}

	m.mu.Lock()
	if len(viewportMode) > 0 && strings.TrimSpace(viewportMode[0]) != "" {
		if strings.EqualFold(strings.TrimSpace(viewportMode[0]), "iphone13") {
			m.viewportMode = "iphone13"
		} else {
			m.viewportMode = "desktop"
		}
	}
	if m.activeAccount == account.ID && m.browserCmd != nil && m.browserCmd.Process != nil && isLocalPortOpen(interactiveVNCPort) {
		m.lastActivityAt = time.Now()
		cdp := m.cdpClient
		vp := m.viewportMode
		m.mu.Unlock()
		if cdp != nil {
			_ = cdp.SetMobileViewport(ctx, vp == "iphone13")
		}
		return nil
	}
	m.lastError = ""
	m.stopBrowserLocked()
	if err := m.ensureDisplayStackLocked(); err != nil {
		m.lastError = err.Error()
		m.mu.Unlock()
		return err
	}
	cleanStaleLocks(profileDir)

	targetURL := strings.TrimSpace(account.TargetURL)
	if targetURL == "" {
		targetURL = "https://muse.ai"
	}

	args := buildChromiumArgs(profileDir, interactiveCDPPort, false, targetURL)
	cmd := exec.Command(m.chromiumBin, args...)
	cmd.Env = append(os.Environ(), "DISPLAY="+interactiveDisplay)
	attachPrefixedLogs("chromium", cmd)
	if err := cmd.Start(); err != nil {
		m.lastError = fmt.Sprintf("start chromium: %v", err)
		m.mu.Unlock()
		return fmt.Errorf("start chromium: %w", err)
	}

	log.Printf("[workspace] Started Chromium pid=%d for account=%s (%s)", cmd.Process.Pid, account.ID, targetURL)
	m.browserCmd = cmd
	m.activeAccount = account.ID
	m.activeLabel = account.Label
	m.activeSinceMs = time.Now().UnixMilli()
	m.lastActivityAt = time.Now()
	m.mu.Unlock()

	go m.attachInteractiveCDP(account.ID)
	go m.watchProcessExit(cmd, account.ID)

	_ = ctx
	return nil
}

// StopWorkspace shuts down the active interactive Chromium process to free VPS RAM.
func (m *Manager) StopWorkspace() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopBrowserLocked()
}

// TriggerAction invokes a Quick-Bar action ("chats", "search", "settings", "sync", "reload", "home") in active Chromium via CDP.
func (m *Manager) TriggerAction(ctx context.Context, accountID, action string) error {
	m.mu.Lock()
	active := m.activeAccount
	cdp := m.cdpClient
	if active == accountID {
		m.lastActivityAt = time.Now()
	}
	m.mu.Unlock()

	if active != accountID || cdp == nil {
		return errors.New("workspace akun ini belum aktif di browser")
	}

	switch action {
	case "chats":
		return cdp.Evaluate(ctx, `document.querySelector('[data-testid="hatch-chat-switcher-trigger"]')?.click()`)
	case "search":
		return cdp.Evaluate(ctx, `document.querySelector('[data-testid="hatch-nav-search"]')?.click()`)
	case "settings":
		return cdp.Evaluate(ctx, `document.querySelector('[data-testid="hatch-dock-more"]')?.click()`)
	case "sync":
		return cdp.Evaluate(ctx, `window.__museSyncUsageNow && window.__museSyncUsageNow(true)`)
	case "reload":
		return cdp.Evaluate(ctx, `location.reload()`)
	case "home":
		return cdp.Navigate(ctx, "https://muse.ai")
	default:
		return errors.New("aksi workspace tidak dikenal")
	}
}

// SyncAccount refreshes quota/session telemetry for an account using its isolated Chromium profile.
func (m *Manager) SyncAccount(ctx context.Context, rec models.AccountRecord) error {
	if m.chromiumBin == "" {
		return errors.New("binary Chromium tidak ditemukan")
	}
	if !m.HasProfileData(rec.ID) {
		return errors.New("profil belum pernah login — buka Workspace untuk login dulu")
	}

	m.mu.Lock()
	isActive := m.activeAccount == rec.ID && m.cdpClient != nil
	cdp := m.cdpClient
	m.mu.Unlock()
	if isActive {
		waitCh := m.registerSyncWaiter(rec.ID)
		defer m.clearSyncWaiter(rec.ID)
		if err := cdp.Evaluate(ctx, `window.__museSyncUsageNow && window.__museSyncUsageNow(true)`); err != nil {
			return err
		}
		select {
		case res := <-waitCh:
			if strings.HasPrefix(res, "ERR:") {
				return errors.New(strings.TrimPrefix(res, "ERR:"))
			}
			return nil
		case <-time.After(8 * time.Second):
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	m.syncMu.Lock()
	defer m.syncMu.Unlock()

	profileDir, err := m.ProfileDir(rec.ID)
	if err != nil {
		return err
	}
	cleanStaleLocks(profileDir)

	m.mu.Lock()
	m.headlessSyncOn = true
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		m.headlessSyncOn = false
		m.mu.Unlock()
	}()

	targetURL := strings.TrimSpace(rec.TargetURL)
	if targetURL == "" {
		targetURL = "https://muse.ai"
	}

	args := buildChromiumArgs(profileDir, headlessSyncCDPPort, true, targetURL)
	cmd := exec.Command(m.chromiumBin, args...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start headless chromium: %w", err)
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}
	}()

	syncCtx, cancel := context.WithTimeout(ctx, 22*time.Second)
	defer cancel()

	wsURL, err := WaitForPageTarget(syncCtx, headlessSyncCDPPort)
	if err != nil {
		return fmt.Errorf("menunggu target CDP headless: %w", err)
	}

	waitCh := m.registerSyncWaiter(rec.ID)
	defer m.clearSyncWaiter(rec.ID)

	start := time.Now()
	client, err := Attach(syncCtx, wsURL, func(ev BridgeEvent) {
		m.handleBridgeEvent(rec.ID, ev, time.Since(start).Milliseconds())
	})
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()

	go func() {
		select {
		case <-time.After(4500 * time.Millisecond):
			_ = client.Evaluate(syncCtx, `window.__museSyncUsageNow && window.__museSyncUsageNow(true)`)
		case <-syncCtx.Done():
		}
	}()

	select {
	case res := <-waitCh:
		if strings.HasPrefix(res, "ERR:") {
			return errors.New(strings.TrimPrefix(res, "ERR:"))
		}
		return nil
	case <-syncCtx.Done():
		return errors.New("sinkronisasi headless timeout (pastikan akun sudah login di Workspace)")
	}
}

// StartIdleWatcher automatically stops idle interactive Chromium beyond IdleSleepMinutes to save RAM.
func (m *Manager) StartIdleWatcher(ctx context.Context, defaultIdleMinutes int) {
	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			settings, err := m.store.GetAppSettings(ctx, 300)
			idleLimit := defaultIdleMinutes
			if err == nil && settings.IdleSleepMinutes >= 0 {
				idleLimit = settings.IdleSleepMinutes
			}
			if idleLimit <= 0 {
				continue
			}

			m.mu.Lock()
			shouldSleep := m.activeAccount != "" && m.browserCmd != nil && time.Since(m.lastActivityAt) > time.Duration(idleLimit)*time.Minute
			if shouldSleep {
				m.stopBrowserLocked()
			}
			m.mu.Unlock()
		}
	}()
}

// Close terminates all running Chromium, VNC, Openbox, and Xvfb child processes cleanly.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopBrowserLocked()
	killCmd(m.vncCmd)
	killCmd(m.openboxCmd)
	killCmd(m.xvfbCmd)
	m.vncCmd = nil
	m.openboxCmd = nil
	m.xvfbCmd = nil
}

func (m *Manager) attachInteractiveCDP(accountID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	wsURL, err := WaitForPageTarget(ctx, interactiveCDPPort)
	if err != nil {
		m.mu.Lock()
		m.lastError = fmt.Sprintf("CDP page target timeout: %v", err)
		m.mu.Unlock()
		return
	}
	client, err := Attach(context.Background(), wsURL, func(ev BridgeEvent) {
		m.handleBridgeEvent(accountID, ev, 0)
	})
	if err != nil {
		m.mu.Lock()
		m.lastError = fmt.Sprintf("CDP attach error: %v", err)
		m.mu.Unlock()
		return
	}

	m.mu.Lock()
	if m.activeAccount != accountID {
		m.mu.Unlock()
		_ = client.Close()
		return
	}
	m.cdpClient = client
	vp := m.viewportMode
	m.mu.Unlock()

	if vp == "iphone13" {
		_ = client.SetMobileViewport(context.Background(), true)
	}
}

func (m *Manager) watchProcessExit(cmd *exec.Cmd, accountID string) {
	err := cmd.Wait()
	m.mu.Lock()
	if m.browserCmd == cmd && m.activeAccount == accountID {
		if m.cdpClient != nil {
			_ = m.cdpClient.Close()
			m.cdpClient = nil
		}
		if err != nil {
			m.lastError = fmt.Sprintf("Chromium exited: %v", err)
		}
		m.browserCmd = nil
		m.activeAccount = ""
		m.activeLabel = ""
		m.activeSinceMs = 0
	}
	m.mu.Unlock()
}

func (m *Manager) ensureDisplayStackLocked() error {
	if m.xvfbCmd == nil || m.xvfbCmd.Process == nil {
		_ = os.Remove("/tmp/.X99-lock")
		_ = os.Remove("/tmp/.X11-unix/X99")
		xvfb := exec.Command("Xvfb", interactiveDisplay, "-screen", "0", "1366x860x24", "-ac", "+extension", "RANDR", "-nolisten", "tcp")
		attachPrefixedLogs("xvfb", xvfb)
		if err := xvfb.Start(); err != nil {
			return fmt.Errorf("start Xvfb: %w", err)
		}
		m.xvfbCmd = xvfb
		go func(c *exec.Cmd) {
			err := c.Wait()
			log.Printf("[xvfb] exited: %v", err)
			m.mu.Lock()
			if m.xvfbCmd == c {
				m.xvfbCmd = nil
			}
			m.mu.Unlock()
		}(xvfb)

		if !waitFileExists("/tmp/.X11-unix/X99", 5*time.Second) {
			return errors.New("Xvfb :99 socket did not appear in /tmp/.X11-unix/X99")
		}
	}

	if m.openboxCmd == nil || m.openboxCmd.Process == nil {
		if obBin, err := exec.LookPath("openbox"); err == nil {
			ob := exec.Command(obBin)
			ob.Env = append(os.Environ(), "DISPLAY="+interactiveDisplay)
			if err := ob.Start(); err == nil {
				m.openboxCmd = ob
				go func(c *exec.Cmd) {
					_ = c.Wait()
					m.mu.Lock()
					if m.openboxCmd == c {
						m.openboxCmd = nil
					}
					m.mu.Unlock()
				}(ob)
			}
		}
	}

	if m.vncCmd == nil || m.vncCmd.Process == nil || !isLocalPortOpen(interactiveVNCPort) {
		killCmd(m.vncCmd)
		m.vncCmd = nil
		vnc := exec.Command(
			"x11vnc",
			"-display", interactiveDisplay,
			"-rfbport", fmt.Sprintf("%d", interactiveVNCPort),
			"-listen", "127.0.0.1",
			"-forever",
			"-shared",
			"-nopw",
			"-xkb",
			"-noxrecord",
			"-noxdamage",
			"-bg", // keep standard foreground? No, remove -bg; wait: use foreground so Wait() tracks it
		)
		// Rebuild clean args without -bg
		vnc = exec.Command(
			"x11vnc",
			"-display", interactiveDisplay,
			"-rfbport", fmt.Sprintf("%d", interactiveVNCPort),
			"-listen", "127.0.0.1",
			"-forever",
			"-shared",
			"-nopw",
			"-xkb",
			"-noxrecord",
			"-noxdamage",
		)
		attachPrefixedLogs("x11vnc", vnc)
		if err := vnc.Start(); err != nil {
			return fmt.Errorf("start x11vnc: %w", err)
		}
		m.vncCmd = vnc
		go func(c *exec.Cmd) {
			err := c.Wait()
			log.Printf("[x11vnc] exited: %v", err)
			m.mu.Lock()
			if m.vncCmd == c {
				m.vncCmd = nil
			}
			m.mu.Unlock()
		}(vnc)

		if !waitLocalPort(interactiveVNCPort, 5*time.Second) {
			return fmt.Errorf("x11vnc failed to listen on 127.0.0.1:%d", interactiveVNCPort)
		}
	}
	return nil
}

func (m *Manager) stopBrowserLocked() {
	if m.cdpClient != nil {
		_ = m.cdpClient.Close()
		m.cdpClient = nil
	}
	if m.browserCmd != nil && m.browserCmd.Process != nil {
		_ = m.browserCmd.Process.Signal(os.Interrupt)
		done := make(chan struct{})
		go func(c *exec.Cmd) {
			_, _ = c.Process.Wait()
			close(done)
		}(m.browserCmd)
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			_ = m.browserCmd.Process.Kill()
			<-done
		}
	}
	m.browserCmd = nil
	m.activeAccount = ""
	m.activeLabel = ""
	m.activeSinceMs = 0
}

func (m *Manager) handleBridgeEvent(accountID string, ev BridgeEvent, latencyMs int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	rec, err := m.store.GetAccount(ctx, accountID)
	if err != nil || rec == nil {
		return
	}
	now := time.Now().UnixMilli()
	rec.UpdatedAt = now

	switch ev.Type {
	case "usage":
		var p UsageEventPayload
		if json.Unmarshal(ev.Payload, &p) != nil {
			return
		}
		p.Quota.SyncedAtEpochMs = now
		rec.UsageQuota = &p.Quota
		rec.Status = "ACTIVE"
		rec.SessionExpired = false
		rec.SyncError = ""
		rec.ConsecutiveFailures = 0
		rec.LastSyncedAt = now
		_ = m.store.UpsertAccount(ctx, rec)

		pct := "-"
		if p.Quota.WeeklyUsedPercent != nil {
			pct = fmt.Sprintf("%d%%", *p.Quota.WeeklyUsedPercent)
		}
		_ = m.store.AddSyncLog(ctx, models.SyncLog{
			AccountID:    rec.ID,
			AccountLabel: rec.Label,
			Status:       "OK",
			HTTPStatus:   200,
			Message:      "Sinkronisasi Chromium sukses (Weekly used: " + pct + ")",
			LatencyMs:    latencyMs,
			CreatedAt:    now,
		})
		m.notifySyncWaiter(accountID, "OK")

	case "session":
		var p SessionEventPayload
		if json.Unmarshal(ev.Payload, &p) != nil {
			return
		}
		if p.VMState != "" {
			rec.VMState = p.VMState
		}
		if p.VMName != "" {
			rec.VMName = p.VMName
		}
		rec.SessionExpired = p.Expired
		if p.Expired {
			rec.SyncError = "Sesi kedaluwarsa (HTTP 401) — login ulang di Workspace"
			rec.ConsecutiveFailures++
			_ = m.store.UpsertAccount(ctx, rec)
			_ = m.store.AddSyncLog(ctx, models.SyncLog{
				AccountID:    rec.ID,
				AccountLabel: rec.Label,
				Status:       "EXPIRED",
				HTTPStatus:   401,
				Message:      rec.SyncError,
				LatencyMs:    latencyMs,
				CreatedAt:    now,
			})
			m.notifySyncWaiter(accountID, "ERR:"+rec.SyncError)
		} else {
			rec.Status = "ACTIVE"
			rec.SyncError = ""
			_ = m.store.UpsertAccount(ctx, rec)
		}

	case "identity":
		var p IdentityEventPayload
		if json.Unmarshal(ev.Payload, &p) == nil && strings.TrimSpace(p.Name) != "" {
			rec.DetectedName = strings.TrimSpace(p.Name)
			rec.Status = "ACTIVE"
			_ = m.store.UpsertAccount(ctx, rec)
		}

	case "approvals":
		var p ApprovalsEventPayload
		if json.Unmarshal(ev.Payload, &p) == nil {
			if p.Count < 0 {
				p.Count = 0
			}
			rec.PendingApprovalsCount = p.Count
			_ = m.store.UpsertAccount(ctx, rec)
		}

	case "tasks":
		var p TasksEventPayload
		if json.Unmarshal(ev.Payload, &p) == nil {
			rec.ScheduledTasks = p.Tasks
			_ = m.store.UpsertAccount(ctx, rec)
		}

	case "incoming_message":
		rec.UnreadCount++
		_ = m.store.UpsertAccount(ctx, rec)

	case "sync_failed":
		var p SyncFailedPayload
		reason := "Data kuota belum tersedia (pastikan akun sudah login di Workspace)"
		if json.Unmarshal(ev.Payload, &p) == nil && strings.TrimSpace(p.Reason) != "" {
			reason = strings.TrimSpace(p.Reason)
		}
		rec.SyncError = reason
		_ = m.store.UpsertAccount(ctx, rec)
		m.notifySyncWaiter(accountID, "ERR:"+reason)
	}
}

func (m *Manager) registerSyncWaiter(accountID string) chan string {
	ch := make(chan string, 1)
	m.syncNotifyMu.Lock()
	m.syncWaiters[accountID] = ch
	m.syncNotifyMu.Unlock()
	return ch
}

func (m *Manager) clearSyncWaiter(accountID string) {
	m.syncNotifyMu.Lock()
	delete(m.syncWaiters, accountID)
	m.syncNotifyMu.Unlock()
}

func (m *Manager) notifySyncWaiter(accountID, result string) {
	m.syncNotifyMu.Lock()
	ch, ok := m.syncWaiters[accountID]
	m.syncNotifyMu.Unlock()
	if ok {
		select {
		case ch <- result:
		default:
		}
	}
}

func buildChromiumArgs(profileDir string, cdpPort int, headless bool, targetURL string) []string {
	args := []string{
		"--user-data-dir=" + profileDir,
		fmt.Sprintf("--remote-debugging-port=%d", cdpPort),
		"--remote-debugging-address=127.0.0.1",
		"--no-sandbox",
		"--disable-dev-shm-usage",
		"--use-gl=angle",
		"--use-angle=swiftshader",
		"--enable-unsafe-swiftshader",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-features=TranslateUI",
		"--disable-blink-features=AutomationControlled",
		"--password-store=basic",
	}
	if headless {
		args = append(args, "--headless=new", "--window-size=1280,800")
	} else {
		args = append(args, "--window-position=0,0", "--window-size=1366,860", "--start-maximized")
	}
	args = append(args, targetURL)
	return args
}

func cleanStaleLocks(profileDir string) {
	for _, name := range []string{"SingletonLock", "SingletonSocket", "SingletonCookie"} {
		_ = os.Remove(filepath.Join(profileDir, name))
	}
}

func detectBinary(preferred string, candidates []string) string {
	if strings.TrimSpace(preferred) != "" {
		if path, err := exec.LookPath(strings.TrimSpace(preferred)); err == nil {
			return path
		}
	}
	for _, c := range candidates {
		if path, err := exec.LookPath(c); err == nil {
			return path
		}
	}
	return ""
}

func attachPrefixedLogs(tag string, cmd *exec.Cmd) {
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return
	}
	go pipeLines(tag, stderr)
}

func pipeLines(tag string, r io.ReadCloser) {
	defer r.Close()
	scanner := bufio.NewScanner(r)
	count := 0
	for scanner.Scan() {
		count++
		if count <= 30 {
			log.Printf("[%s] %s", tag, scanner.Text())
		}
	}
}

func killCmd(cmd *exec.Cmd) {
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	}
}

func isLocalPortOpen(port int) bool {
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	conn, err := net.DialTimeout("tcp", addr, 250*time.Millisecond)
	if err == nil {
		_ = conn.Close()
		return true
	}
	return false
}

func waitLocalPort(port int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if isLocalPortOpen(port) {
			return true
		}
		time.Sleep(150 * time.Millisecond)
	}
	return false
}

func waitFileExists(path string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

func dirSizeBytes(root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, infoErr := d.Info(); infoErr == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}
