package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"muse-multi-web/internal/models"
)

const promptCDPPort = 9224

// ErrSessionExpired indicates the Muse account is logged out / expired and eligible for failover.
var ErrSessionExpired = errors.New("sesi akun Muse belum login atau kedaluwarsa")

// IsFailoverWorthy determines whether an execution error should trigger automatic account failover.
func IsFailoverWorthy(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrSessionExpired) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "expired") ||
		strings.Contains(msg, "login") ||
		strings.Contains(msg, "quota") ||
		strings.Contains(msg, "limit") ||
		strings.Contains(msg, "429") ||
		strings.Contains(msg, "401") ||
		strings.Contains(msg, "composer") ||
		strings.Contains(msg, "timeout")
}

type museDomSnapshot struct {
	Count      int    `json:"count"`
	LastText   string `json:"last_text"`
	Generating bool   `json:"generating"`
	LoggedOut  bool   `json:"logged_out"`
	ErrorText  string `json:"error_text"`
}

// ExecutePrompt sends a prompt to https://muse.ai using rec's isolated Chromium profile,
// streams incremental response deltas via onDelta, and returns the final assistant answer.
func (m *Manager) ExecutePrompt(
	ctx context.Context,
	rec models.AccountRecord,
	prompt string,
	onDelta func(delta string),
) (string, error) {
	if strings.TrimSpace(prompt) == "" {
		return "", errors.New("prompt tidak boleh kosong")
	}
	if m.chromiumBin == "" {
		return "", errors.New("binary Chromium tidak tersedia di host ini (jalankan di container Coolify)")
	}
	if !m.HasProfileData(rec.ID) {
		return "", fmt.Errorf("%w (%s belum login di Workspace)", ErrSessionExpired, rec.Label)
	}

	// Fast path: reuse warm interactive CDP if this account is currently open
	m.mu.Lock()
	isActive := m.activeAccount == rec.ID && m.cdpClient != nil
	liveCDP := m.cdpClient
	if isActive {
		m.lastActivityAt = time.Now()
	}
	m.mu.Unlock()

	if isActive && liveCDP != nil {
		m.promptMu.Lock()
		defer m.promptMu.Unlock()
		return m.drivePromptCDP(ctx, rec, liveCDP, prompt, onDelta)
	}

	// Headless path: acquire syncMu + promptMu so only one headless browser runs at once
	m.promptMu.Lock()
	defer m.promptMu.Unlock()
	m.syncMu.Lock()
	defer m.syncMu.Unlock()

	profileDir, err := m.ProfileDir(rec.ID)
	if err != nil {
		return "", err
	}
	cleanStaleLocks(profileDir)

	targetURL := strings.TrimSpace(rec.TargetURL)
	if targetURL == "" {
		targetURL = "https://muse.ai"
	}

	args := buildChromiumArgs(profileDir, promptCDPPort, true, targetURL)
	cmd := exec.Command(m.chromiumBin, args...)
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("start headless prompt chromium: %w", err)
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}
	}()

	wsURL, err := WaitForPageTarget(ctx, promptCDPPort)
	if err != nil {
		return "", fmt.Errorf("menunggu target CDP prompt: %w", err)
	}

	client, err := Attach(ctx, wsURL, func(ev BridgeEvent) {
		m.handleBridgeEvent(rec.ID, ev, 0)
	})
	if err != nil {
		return "", err
	}
	defer func() { _ = client.Close() }()

	return m.drivePromptCDP(ctx, rec, client, prompt, onDelta)
}

func (m *Manager) drivePromptCDP(
	ctx context.Context,
	rec models.AccountRecord,
	client *CDPClient,
	prompt string,
	onDelta func(delta string),
) (string, error) {
	// Wait up to 12s for Muse chat composer (or detect login screen early)
	readyDeadline := time.Now().Add(12 * time.Second)
	var composerReady bool
	for time.Now().Before(readyDeadline) {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		stateJSON, err := client.EvaluateString(ctx, checkComposerJS)
		if err == nil && stateJSON != "" {
			var st struct {
				Ready     bool `json:"ready"`
				LoggedOut bool `json:"logged_out"`
			}
			if json.Unmarshal([]byte(stateJSON), &st) == nil {
				if st.LoggedOut {
					m.markAccountExpired(rec.ID)
					return "", fmt.Errorf("%w (%s)", ErrSessionExpired, rec.Label)
				}
				if st.Ready {
					composerReady = true
					break
				}
			}
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(450 * time.Millisecond):
		}
	}
	if !composerReady {
		return "", fmt.Errorf("kolom chat muse.ai tidak ditemukan untuk akun %s (pastikan sudah login)", rec.Label)
	}

	// Capture initial assistant count before submitting prompt
	beforeSnap, err := readDomSnapshot(ctx, client)
	if err != nil {
		return "", err
	}

	// Submit prompt into Muse composer
	promptJSON, _ := json.Marshal(prompt)
	submitExpr := fmt.Sprintf(submitPromptJSTemplate, string(promptJSON))
	submitRes, err := client.EvaluateString(ctx, submitExpr)
	if err != nil {
		return "", fmt.Errorf("gagal mengirim prompt ke Muse: %w", err)
	}
	if submitRes != "OK" {
		return "", fmt.Errorf("gagal mengisi composer Muse (%s)", submitRes)
	}

	// Stream assistant response by polling DOM deltas
	lastEmittedLen := 0
	var lastText string
	var stableSince time.Time
	startedAt := time.Now()
	pollTicker := time.NewTicker(350 * time.Millisecond)
	defer pollTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			if lastText != "" {
				return lastText, nil
			}
			return "", ctx.Err()
		case <-pollTicker.C:
		}

		snap, snapErr := readDomSnapshot(ctx, client)
		if snapErr != nil {
			continue
		}
		if snap.LoggedOut {
			m.markAccountExpired(rec.ID)
			return "", fmt.Errorf("%w (%s)", ErrSessionExpired, rec.Label)
		}
		if snap.ErrorText != "" && lastText == "" {
			return "", errors.New(snap.ErrorText)
		}

		hasNewReply := snap.Count > beforeSnap.Count ||
			(snap.Count == beforeSnap.Count && snap.LastText != "" && snap.LastText != beforeSnap.LastText)

		if hasNewReply && snap.LastText != "" {
			current := snap.LastText
			if len(current) > lastEmittedLen && strings.HasPrefix(current, lastText) {
				delta := current[lastEmittedLen:]
				if delta != "" && onDelta != nil {
					onDelta(delta)
				}
				lastEmittedLen = len(current)
				lastText = current
				stableSince = time.Now()
			} else if current != lastText {
				// Full replacement if text reformatted
				if onDelta != nil && lastEmittedLen == 0 {
					onDelta(current)
				}
				lastText = current
				lastEmittedLen = len(current)
				stableSince = time.Now()
			}
		}

		if lastText != "" && !snap.Generating && !stableSince.IsZero() && time.Since(stableSince) >= 1800*time.Millisecond {
			// Best-effort refresh quota silently
			_ = client.Evaluate(ctx, `window.__museSyncUsageNow && window.__museSyncUsageNow(false)`)
			return lastText, nil
		}

		if lastText == "" && time.Since(startedAt) > 45*time.Second && !snap.Generating {
			return "", errors.New("tidak ada balasan dari Muse setelah 45 detik")
		}
	}
}

func (m *Manager) markAccountExpired(accountID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if rec, err := m.store.GetAccount(ctx, accountID); err == nil && rec != nil {
		rec.SessionExpired = true
		rec.SyncError = "Sesi kedaluwarsa — silakan login ulang di Workspace"
		rec.UpdatedAt = time.Now().UnixMilli()
		_ = m.store.UpsertAccount(ctx, rec)
	}
}

func readDomSnapshot(ctx context.Context, client *CDPClient) (*museDomSnapshot, error) {
	raw, err := client.EvaluateString(ctx, domSnapshotJS)
	if err != nil {
		return nil, err
	}
	var snap museDomSnapshot
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		return nil, err
	}
	return &snap, nil
}

const checkComposerJS = `(function(){
  try {
    var href = (location.href || '').toLowerCase();
    var hasLoginBtn = !!document.querySelector('a[href*="login"], button[data-testid*="login" i]');
    var textarea = document.querySelector('textarea:not([disabled]), [contenteditable="true"][role="textbox"], [data-testid*="composer"] textarea, [data-testid*="chat-input"]');
    var loggedOut = !textarea && (href.indexOf('/login') !== -1 || href.indexOf('auth') !== -1 || hasLoginBtn);
    return JSON.stringify({ ready: !!textarea, logged_out: loggedOut });
  } catch (e) {
    return JSON.stringify({ ready: false, logged_out: false });
  }
})()`

const submitPromptJSTemplate = `(function(text){
  try {
    var el = document.querySelector('textarea:not([disabled]), [contenteditable="true"][role="textbox"], [data-testid*="composer"] textarea, [data-testid*="chat-input"]');
    if (!el) return 'NO_COMPOSER';
    el.focus();
    if (el.tagName === 'TEXTAREA' || el.tagName === 'INPUT') {
      var proto = el.tagName === 'TEXTAREA' ? window.HTMLTextAreaElement.prototype : window.HTMLInputElement.prototype;
      var desc = Object.getOwnPropertyDescriptor(proto, 'value');
      if (desc && desc.set) {
        desc.set.call(el, text);
      } else {
        el.value = text;
      }
      el.dispatchEvent(new Event('input', { bubbles: true }));
      el.dispatchEvent(new Event('change', { bubbles: true }));
    } else {
      el.textContent = text;
      el.dispatchEvent(new InputEvent('input', { bubbles: true, inputType: 'insertText', data: text }));
    }
    setTimeout(function() {
      var sendBtn = document.querySelector('button[type="submit"]:not([disabled]), button[aria-label*="send" i]:not([disabled]), button[data-testid*="send" i]:not([disabled])');
      if (sendBtn) {
        sendBtn.click();
      } else {
        el.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', code: 'Enter', keyCode: 13, which: 13, bubbles: true }));
      }
    }, 120);
    return 'OK';
  } catch (e) {
    return 'ERR:' + String(e);
  }
})(%s)`

const domSnapshotJS = `(function(){
  try {
    var msgs = document.querySelectorAll('[aria-label*="Assistant message" i], [data-testid*="assistant-message" i], [data-role="assistant"], [data-message-author-role="assistant"]');
    var count = msgs.length;
    var lastText = '';
    if (count > 0) {
      var last = msgs[count - 1];
      lastText = (last.innerText || last.textContent || '').trim();
    }
    var stopBtn = document.querySelector('button[aria-label*="stop" i], button[data-testid*="stop" i], [data-testid*="streaming"]');
    var href = (location.href || '').toLowerCase();
    var hasComposer = !!document.querySelector('textarea:not([disabled]), [contenteditable="true"][role="textbox"], [data-testid*="composer"] textarea');
    var loggedOut = !hasComposer && (href.indexOf('/login') !== -1 || href.indexOf('auth') !== -1);
    var errEl = document.querySelector('[role="alert"][data-testid*="error" i], [data-testid*="quota-exceeded" i]');
    var errText = errEl ? (errEl.innerText || '').trim().slice(0, 180) : '';
    return JSON.stringify({
      count: count,
      last_text: lastText,
      generating: !!stopBtn,
      logged_out: loggedOut,
      error_text: errText
    });
  } catch (e) {
    return JSON.stringify({ count: 0, last_text: '', generating: false, logged_out: false, error_text: '' });
  }
})()`
