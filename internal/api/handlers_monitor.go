package api

import (
	"math"
	"net/http"
	"runtime"

	"muse-multi-web/internal/models"
	"muse-multi-web/internal/muse"
)

func (s *Server) handleTelemetry(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	records, err := s.store.ListAccounts(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat data telemetri")
		return
	}
	dtos := make([]models.AccountDTO, 0, len(records))
	encryptedCount := 0
	for _, rec := range records {
		dto := s.syncer.ToDTO(rec)
		if dto.HasProfile || (rec.EncryptedCookies != "" && rec.CookieCount > 0) {
			encryptedCount++
		}
		dtos = append(dtos, dto)
	}

	activity, err := s.store.GetRecentDailyActivity(ctx, 7)
	if err != nil || activity == nil {
		activity = []models.DailyActivityPoint{}
	}
	logs, err := s.store.ListSyncLogs(ctx, 30)
	if err != nil || logs == nil {
		logs = []models.SyncLog{}
	}
	settings, err := s.store.GetAppSettings(ctx, s.cfg.SyncIntervalSeconds)
	if err != nil {
		settings = models.AppSettings{SyncIntervalSeconds: s.cfg.SyncIntervalSeconds, BackgroundSyncEnabled: true}
	}

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	round2 := func(b uint64) float64 {
		return math.Round((float64(b)/(1024*1024))*100) / 100
	}

	snap := models.TelemetrySnapshot{
		GoHeapAllocMB:     round2(mem.HeapAlloc),
		GoHeapSysMB:       round2(mem.HeapSys),
		GoGoroutines:      runtime.NumGoroutine(),
		DBSizeBytes:       s.store.DBFileSize(),
		TotalAccounts:     len(records),
		EncryptedAccounts: encryptedCount,
		NextSyncAtEpochMs: s.syncer.NextSyncAtEpochMs(),
		SyncIntervalSec:   settings.SyncIntervalSeconds,
		BackgroundSyncOn:  settings.BackgroundSyncEnabled,
		MuseProbe:         s.syncer.LastProbe(ctx, false),
		DailyActivity:     activity,
		RecentLogs:        logs,
		PoolSummary:       muse.BuildPoolSummary(dtos),
		BrowserStatus:     s.browserMgr.Capabilities(),
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleProbeNow(w http.ResponseWriter, r *http.Request) {
	probe := s.syncer.LastProbe(r.Context(), true)
	writeJSON(w, http.StatusOK, map[string]any{"muse_probe": probe})
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetAppSettings(r.Context(), s.cfg.SyncIntervalSeconds)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat pengaturan")
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var req models.AppSettings
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Payload pengaturan tidak valid")
		return
	}
	if err := s.store.SaveAppSettings(r.Context(), req); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan pengaturan")
		return
	}
	updated, _ := s.store.GetAppSettings(r.Context(), s.cfg.SyncIntervalSeconds)
	writeJSON(w, http.StatusOK, updated)
}
