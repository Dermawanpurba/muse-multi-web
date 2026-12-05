package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"muse-multi-web/internal/models"
	"muse-multi-web/internal/muse"

	"github.com/google/uuid"
)

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

type accountPayload struct {
	Label      string `json:"label"`
	AccentID   string `json:"accent_id"`
	TargetURL  string `json:"target_url"`
	RawCookies string `json:"raw_cookies"`
	TestOnSave bool   `json:"test_on_save"`
}

var validAccents = map[string]bool{
	"mint": true, "amber": true, "coral": true, "lavender": true, "emerald": true, "cyan": true,
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Format JSON login tidak valid")
		return
	}
	ip := clientIP(r)
	token, retrySec, err := s.auth.Authenticate(r.Context(), ip, req.Username, req.Password)
	if err != nil {
		if retrySec > 0 {
			w.Header().Set("Retry-After", fmt.Sprintf("%d", retrySec))
			writeJSON(w, http.StatusTooManyRequests, map[string]any{
				"error":               err.Error(),
				"retry_after_seconds": retrySec,
			})
			return
		}
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	s.auth.SetSessionCookie(w, token)
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"username":      s.cfg.AdminUsername,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.auth.ClearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
}

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	user, ok := s.auth.VerifyRequest(r)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"username":      user,
	})
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var req changePasswordRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Payload tidak valid")
		return
	}
	if len(req.NewPassword) < 8 {
		writeError(w, http.StatusBadRequest, "Password baru minimal 8 karakter")
		return
	}
	newToken, err := s.auth.ChangePassword(r.Context(), req.CurrentPassword, req.NewPassword)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.auth.SetSessionCookie(w, newToken)
	writeJSON(w, http.StatusOK, map[string]any{"updated": true})
}

func (s *Server) handleListAccounts(w http.ResponseWriter, r *http.Request) {
	records, err := s.store.ListAccounts(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat daftar akun")
		return
	}
	dtos := make([]models.AccountDTO, 0, len(records))
	for _, rec := range records {
		dtos = append(dtos, s.syncer.ToDTO(rec))
	}
	pool := muse.BuildPoolSummary(dtos)
	writeJSON(w, http.StatusOK, map[string]any{
		"accounts":       dtos,
		"pool_summary":   pool,
		"browser_status": s.browserMgr.Capabilities(),
	})
}

func (s *Server) handleCreateAccount(w http.ResponseWriter, r *http.Request) {
	var req accountPayload
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Payload akun tidak valid")
		return
	}
	label := strings.TrimSpace(req.Label)
	if label == "" || len(label) > 64 {
		writeError(w, http.StatusBadRequest, "Nama profil wajib diisi (maks 64 karakter)")
		return
	}
	accent := strings.TrimSpace(req.AccentID)
	if !validAccents[accent] {
		accent = "mint"
	}
	targetURL, err := muse.ValidateTargetURL(req.TargetURL)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	now := time.Now().UnixMilli()
	rec := &models.AccountRecord{
		ID:        "muse_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12],
		Label:     label,
		AccentID:  accent,
		Status:    "NEW",
		TargetURL: targetURL,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if strings.TrimSpace(req.RawCookies) != "" {
		cookies, parseErr := muse.ParseCookies(req.RawCookies)
		if parseErr != nil {
			writeError(w, http.StatusBadRequest, "Cookie tidak valid: "+parseErr.Error())
			return
		}
		if encErr := s.syncer.SaveAccountCookies(rec, cookies); encErr != nil {
			writeError(w, http.StatusInternalServerError, "Gagal mengenkripsi cookie")
			return
		}
		rec.Status = "ACTIVE"
	}

	if err := s.store.UpsertAccount(r.Context(), rec); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan akun")
		return
	}

	dto := s.syncer.ToDTO(*rec)
	var syncWarning string
	if req.TestOnSave && (dto.HasCookies || dto.HasProfile) {
		synced, syncErr := s.syncer.SyncAccount(r.Context(), rec.ID)
		if syncErr != nil {
			syncWarning = syncErr.Error()
		} else if synced != nil {
			dto = *synced
		}
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"account":      dto,
		"sync_warning": syncWarning,
	})
}

func (s *Server) handleUpdateAccount(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rec, err := s.store.GetAccount(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membaca akun")
		return
	}
	if rec == nil {
		writeError(w, http.StatusNotFound, "Akun tidak ditemukan")
		return
	}

	var req accountPayload
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Payload update tidak valid")
		return
	}
	if lbl := strings.TrimSpace(req.Label); lbl != "" {
		if len(lbl) > 64 {
			writeError(w, http.StatusBadRequest, "Nama profil maksimal 64 karakter")
			return
		}
		rec.Label = lbl
	}
	if accent := strings.TrimSpace(req.AccentID); validAccents[accent] {
		rec.AccentID = accent
	}
	if strings.TrimSpace(req.TargetURL) != "" {
		targetURL, urlErr := muse.ValidateTargetURL(req.TargetURL)
		if urlErr != nil {
			writeError(w, http.StatusBadRequest, urlErr.Error())
			return
		}
		rec.TargetURL = targetURL
	}

	if strings.TrimSpace(req.RawCookies) != "" {
		cookies, parseErr := muse.ParseCookies(req.RawCookies)
		if parseErr != nil {
			writeError(w, http.StatusBadRequest, "Cookie tidak valid: "+parseErr.Error())
			return
		}
		if encErr := s.syncer.SaveAccountCookies(rec, cookies); encErr != nil {
			writeError(w, http.StatusInternalServerError, "Gagal mengenkripsi cookie")
			return
		}
		rec.SessionExpired = false
		rec.SyncError = ""
		rec.ConsecutiveFailures = 0
		rec.Status = "ACTIVE"
	}

	rec.UpdatedAt = time.Now().UnixMilli()
	if err := s.store.UpsertAccount(r.Context(), rec); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memperbarui akun")
		return
	}

	dto := s.syncer.ToDTO(*rec)
	var syncWarning string
	if req.TestOnSave && (dto.HasCookies || dto.HasProfile) {
		synced, syncErr := s.syncer.SyncAccount(r.Context(), rec.ID)
		if syncErr != nil {
			syncWarning = syncErr.Error()
		} else if synced != nil {
			dto = *synced
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"account":      dto,
		"sync_warning": syncWarning,
	})
}

func (s *Server) handleDeleteAccount(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	_ = s.browserMgr.DeleteProfileDir(id)
	deleted, err := s.store.DeleteAccount(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menghapus akun")
		return
	}
	if !deleted {
		writeError(w, http.StatusNotFound, "Akun tidak ditemukan")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

func (s *Server) handleSyncAccount(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	dto, err := s.syncer.SyncAccount(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"account": dto})
}

func (s *Server) handleSyncAll(w http.ResponseWriter, r *http.Request) {
	count, err := s.syncer.SyncAll(r.Context(), false)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyinkronkan semua akun")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"synced_count": count})
}

func (s *Server) handleResetSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rec, err := s.store.GetAccount(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membaca akun")
		return
	}
	if rec == nil {
		writeError(w, http.StatusNotFound, "Akun tidak ditemukan")
		return
	}
	_ = s.browserMgr.DeleteProfileDir(id)
	_ = s.syncer.SaveAccountCookies(rec, nil)
	rec.Status = "NEW"
	rec.SessionExpired = false
	rec.SyncError = ""
	rec.ConsecutiveFailures = 0
	rec.DetectedName = ""
	rec.VMState = ""
	rec.VMName = ""
	rec.UsageQuota = nil
	rec.UpdatedAt = time.Now().UnixMilli()
	if err := s.store.UpsertAccount(r.Context(), rec); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal mereset sesi")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"account": s.syncer.ToDTO(*rec)})
}

func (s *Server) handleRecordOpen(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.RecordOpen(r.Context(), id); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal mencatat aktivitas buka workspace")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recorded": true})
}

func (s *Server) handleBestPoolAccount(w http.ResponseWriter, r *http.Request) {
	records, err := s.store.ListAccounts(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat akun")
		return
	}
	dtos := make([]models.AccountDTO, 0, len(records))
	for _, rec := range records {
		dtos = append(dtos, s.syncer.ToDTO(rec))
	}
	best := muse.SelectBestAccount(dtos)
	writeJSON(w, http.StatusOK, map[string]any{
		"best_account": best,
		"pool_summary": muse.BuildPoolSummary(dtos),
	})
}

type workspaceActionRequest struct {
	Action string `json:"action"`
}

func (s *Server) handleWorkspaceStatus(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"browser_status": s.browserMgr.Capabilities(),
	})
}

func (s *Server) handleWorkspaceDebug(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.browserMgr.DebugStatus(r.Context()))
}

type workspaceStartRequest struct {
	Viewport string `json:"viewport"`
}

type workspaceViewportRequest struct {
	Viewport string `json:"viewport"`
}

func (s *Server) handleWorkspaceStart(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rec, err := s.store.GetAccount(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membaca akun")
		return
	}
	if rec == nil {
		writeError(w, http.StatusNotFound, "Akun tidak ditemukan")
		return
	}

	var req workspaceStartRequest
	_ = decodeJSONBody(r, &req)

	_ = s.store.RecordOpen(r.Context(), id)
	if err := s.browserMgr.OpenWorkspace(r.Context(), *rec, req.Viewport); err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"browser_status": s.browserMgr.Capabilities(),
		"vnc_url":        "/vnc-static/vnc.html?autoconnect=true&resize=scale&reconnect=true&show_dot=true&path=api/workspace/vnc",
	})
}

func (s *Server) handleWorkspaceViewport(w http.ResponseWriter, r *http.Request) {
	var req workspaceViewportRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Payload viewport tidak valid")
		return
	}
	if err := s.browserMgr.SetViewportMode(r.Context(), req.Viewport); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"browser_status": s.browserMgr.Capabilities(),
	})
}

func (s *Server) handleWorkspaceStop(w http.ResponseWriter, _ *http.Request) {
	s.browserMgr.StopWorkspace()
	writeJSON(w, http.StatusOK, map[string]any{
		"browser_status": s.browserMgr.Capabilities(),
	})
}

func (s *Server) handleWorkspaceAction(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req workspaceActionRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Payload aksi workspace tidak valid")
		return
	}
	if err := s.browserMgr.TriggerAction(r.Context(), id, req.Action); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"triggered": true})
}

func clientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		if len(parts) > 0 && strings.TrimSpace(parts[0]) != "" {
			return strings.TrimSpace(parts[0])
		}
	}
	return r.RemoteAddr
}
