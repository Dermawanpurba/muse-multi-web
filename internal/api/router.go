package api

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"muse-multi-web/internal/auth"
	"muse-multi-web/internal/browser"
	"muse-multi-web/internal/config"
	"muse-multi-web/internal/db"
	"muse-multi-web/internal/muse"
	"muse-multi-web/internal/router"
	"muse-multi-web/internal/web"
)

// Server wires together HTTP handlers, auth middleware, 9Router /v1 gateway,
// Remote Chromium VNC workspace, Chat/Agent Studio, and embedded SPA assets.
type Server struct {
	cfg        *config.Config
	store      *db.Store
	auth       *auth.Manager
	syncer     *muse.Syncer
	proxy      *muse.ProxyHandler
	client     *muse.Client
	browserMgr *browser.Manager
	gateway    *router.Gateway
}

// NewServer creates a fully configured HTTP handler tree.
func NewServer(
	cfg *config.Config,
	store *db.Store,
	authMgr *auth.Manager,
	syncer *muse.Syncer,
	client *muse.Client,
	browserMgr *browser.Manager,
	gateway *router.Gateway,
) http.Handler {
	s := &Server{
		cfg:        cfg,
		store:      store,
		auth:       authMgr,
		syncer:     syncer,
		proxy:      muse.NewProxyHandler(store, syncer),
		client:     client,
		browserMgr: browserMgr,
		gateway:    gateway,
	}

	mux := http.NewServeMux()

	// Public routes
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/auth/me", s.handleAuthMe)

	// 9Router-compatible OpenAI & Anthropic Gateway (/v1/*) authenticated via Bearer / x-api-key
	v1Mux := http.NewServeMux()
	v1Mux.HandleFunc("GET /v1/models", s.gateway.HandleListModels)
	v1Mux.HandleFunc("POST /v1/chat/completions", s.gateway.HandleOpenAIChatCompletions)
	v1Mux.HandleFunc("POST /v1/messages", s.gateway.HandleAnthropicMessages)
	mux.Handle("/v1/", s.gateway.RequireAPIKey(v1Mux))

	// Protected owner API routes
	protectedAPI := http.NewServeMux()
	protectedAPI.HandleFunc("POST /api/auth/change-password", s.handleChangePassword)
	protectedAPI.HandleFunc("GET /api/accounts", s.handleListAccounts)
	protectedAPI.HandleFunc("POST /api/accounts", s.handleCreateAccount)
	protectedAPI.HandleFunc("PUT /api/accounts/{id}", s.handleUpdateAccount)
	protectedAPI.HandleFunc("DELETE /api/accounts/{id}", s.handleDeleteAccount)
	protectedAPI.HandleFunc("POST /api/accounts/{id}/sync", s.handleSyncAccount)
	protectedAPI.HandleFunc("POST /api/accounts/{id}/reset-session", s.handleResetSession)
	protectedAPI.HandleFunc("POST /api/accounts/{id}/open", s.handleRecordOpen)
	protectedAPI.HandleFunc("POST /api/accounts/sync-all", s.handleSyncAll)
	protectedAPI.HandleFunc("GET /api/pool/best", s.handleBestPoolAccount)
	protectedAPI.HandleFunc("GET /api/monitor/telemetry", s.handleTelemetry)
	protectedAPI.HandleFunc("POST /api/monitor/probe", s.handleProbeNow)
	protectedAPI.HandleFunc("GET /api/settings", s.handleGetSettings)
	protectedAPI.HandleFunc("PUT /api/settings", s.handleUpdateSettings)

	// Remote Chromium Workspace + noVNC + iPhone 13 viewport endpoints
	protectedAPI.HandleFunc("GET /api/workspace/status", s.handleWorkspaceStatus)
	protectedAPI.HandleFunc("GET /api/workspace/debug", s.handleWorkspaceDebug)
	protectedAPI.HandleFunc("POST /api/workspace/stop", s.handleWorkspaceStop)
	protectedAPI.HandleFunc("POST /api/workspace/viewport", s.handleWorkspaceViewport)
	protectedAPI.HandleFunc("POST /api/workspace/{id}/start", s.handleWorkspaceStart)
	protectedAPI.HandleFunc("POST /api/workspace/{id}/action", s.handleWorkspaceAction)
	protectedAPI.Handle("/api/workspace/vnc", browserMgr.VNCWebSocketHandler())

	// 9Router Management endpoints
	protectedAPI.HandleFunc("GET /api/router/overview", s.handleRouterOverview)
	protectedAPI.HandleFunc("PUT /api/router/config", s.handleUpdateRouterConfig)
	protectedAPI.HandleFunc("POST /api/router/keys", s.handleCreateRouterKey)
	protectedAPI.HandleFunc("DELETE /api/router/keys/{id}", s.handleDeleteRouterKey)
	protectedAPI.HandleFunc("POST /api/router/test", s.handleRouterTestPrompt)

	// Direct Web Chat & Agent Studio endpoints
	protectedAPI.HandleFunc("GET /api/chat/threads", s.handleListChatThreads)
	protectedAPI.HandleFunc("POST /api/chat/threads", s.handleCreateChatThread)
	protectedAPI.HandleFunc("DELETE /api/chat/threads/{id}", s.handleDeleteChatThread)
	protectedAPI.HandleFunc("GET /api/chat/threads/{id}/messages", s.handleListChatMessages)
	protectedAPI.HandleFunc("POST /api/chat/threads/{id}/send", s.handleSendChatMessage)

	mux.Handle("/api/", s.auth.RequireAuth(protectedAPI))
	mux.Handle("/proxy/", s.auth.RequireAuth(s.proxy))
	mux.Handle("/vnc-static/", s.auth.RequireAuth(http.StripPrefix("/vnc-static/", http.FileServer(http.Dir(browserMgr.NoVNCDir())))))
	mux.Handle("/", s.spaHandler())

	return auth.SecurityHeaders(mux)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ping(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "error", "db": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "db": "ok"})
}

func (s *Server) spaHandler() http.Handler {
	distFS, err := fs.Sub(web.DistFS, "dist")
	if err != nil {
		return http.NotFoundHandler()
	}
	fileServer := http.FileServer(http.FS(distFS))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/v1/") || strings.HasPrefix(r.URL.Path, "/proxy/") || strings.HasPrefix(r.URL.Path, "/vnc-static/") {
			http.NotFound(w, r)
			return
		}

		cleanPath := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if cleanPath == "" {
			cleanPath = "index.html"
		}

		if info, statErr := fs.Stat(distFS, cleanPath); statErr == nil && !info.IsDir() {
			if strings.HasPrefix(cleanPath, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			fileServer.ServeHTTP(w, r)
			return
		}

		data, readErr := fs.ReadFile(distFS, "index.html")
		if readErr != nil {
			http.Error(w, "Frontend assets not built", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(data)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"error": message})
}

func decodeJSONBody(r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}
