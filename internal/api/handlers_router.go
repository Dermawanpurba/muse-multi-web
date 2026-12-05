package api

import (
	"net/http"
	"strings"
	"time"

	"muse-multi-web/internal/models"
	"muse-multi-web/internal/router"

	"github.com/google/uuid"
)

type createRouterKeyRequest struct {
	Name string `json:"name"`
}

type routerTestRequest struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
}

func (s *Server) handleRouterOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cfg, err := s.store.GetRouterConfig(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat konfigurasi 9Router")
		return
	}
	keys, err := s.store.ListRouterAPIKeys(ctx)
	if err != nil {
		keys = []models.RouterAPIKey{}
	}
	logs, err := s.store.ListRouterLogs(ctx, 50)
	if err != nil {
		logs = []models.RouterLog{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"config":         cfg,
		"keys":           keys,
		"logs":           logs,
		"virtual_models": s.gateway.VirtualModels(ctx),
	})
}

func (s *Server) handleUpdateRouterConfig(w http.ResponseWriter, r *http.Request) {
	var req models.RouterConfig
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Payload konfigurasi router tidak valid")
		return
	}
	if err := s.store.SaveRouterConfig(r.Context(), req); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan konfigurasi router")
		return
	}
	updated, _ := s.store.GetRouterConfig(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"config": updated})
}

func (s *Server) handleCreateRouterKey(w http.ResponseWriter, r *http.Request) {
	var req createRouterKeyRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Payload pembuatan API key tidak valid")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 64 {
		writeError(w, http.StatusBadRequest, "Nama API key wajib diisi (maks 64 karakter)")
		return
	}

	plaintext, prefix, shaHex, err := router.GenerateAPIKey()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membuat API key")
		return
	}

	keyRec := models.RouterAPIKey{
		ID:        "rkey_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12],
		Name:      name,
		KeyPrefix: prefix,
		Active:    true,
		CreatedAt: time.Now().UnixMilli(),
	}
	if err := s.store.CreateRouterAPIKey(r.Context(), keyRec, shaHex); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan API key")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"key":       keyRec,
		"plaintext": plaintext, // Shown once only
	})
}

func (s *Server) handleDeleteRouterKey(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	deleted, err := s.store.DeleteRouterAPIKey(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menghapus API key")
		return
	}
	if !deleted {
		writeError(w, http.StatusNotFound, "API key tidak ditemukan")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

func (s *Server) handleRouterTestPrompt(w http.ResponseWriter, r *http.Request) {
	var req routerTestRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Payload tes router tidak valid")
		return
	}
	if strings.TrimSpace(req.Prompt) == "" {
		writeError(w, http.StatusBadRequest, "Prompt tes tidak boleh kosong")
		return
	}
	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = "muse-auto"
	}

	res, err := s.gateway.ExecuteWithFailover(r.Context(), "owner-console", "test", model, req.Prompt, nil)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"account_id":     res.AccountID,
		"account_label":  res.AccountLabel,
		"failover_count": res.FailoverCount,
		"latency_ms":     res.LatencyMs,
		"response":       res.ResponseText,
	})
}
