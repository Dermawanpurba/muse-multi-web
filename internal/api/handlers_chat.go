package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"muse-multi-web/internal/models"

	"github.com/google/uuid"
)

type createThreadRequest struct {
	Title string `json:"title"`
	Mode  string `json:"mode"`
	Model string `json:"model"`
}

type sendChatRequest struct {
	Content string `json:"content"`
	Mode    string `json:"mode"`
	Model   string `json:"model"`
}

func (s *Server) handleListChatThreads(w http.ResponseWriter, r *http.Request) {
	threads, err := s.store.ListChatThreads(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat riwayat percakapan")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"threads": threads})
}

func (s *Server) handleCreateChatThread(w http.ResponseWriter, r *http.Request) {
	var req createThreadRequest
	_ = decodeJSONBody(r, &req)
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "Percakapan Baru"
	}
	mode := normalizeChatMode(req.Mode)
	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = "muse-auto"
	}
	now := time.Now().UnixMilli()
	thread := models.ChatThread{
		ID:        "thr_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12],
		Title:     title,
		Mode:      mode,
		Model:     model,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.store.CreateChatThread(r.Context(), thread); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membuat percakapan baru")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"thread": thread})
}

func (s *Server) handleDeleteChatThread(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	deleted, err := s.store.DeleteChatThread(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menghapus percakapan")
		return
	}
	if !deleted {
		writeError(w, http.StatusNotFound, "Percakapan tidak ditemukan")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleListChatMessages(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	thread, err := s.store.GetChatThread(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat percakapan")
		return
	}
	if thread == nil {
		writeError(w, http.StatusNotFound, "Percakapan tidak ditemukan")
		return
	}
	msgs, err := s.store.ListChatMessages(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat pesan")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"thread":   thread,
		"messages": msgs,
	})
}

// handleSendChatMessage executes Chat or autonomous 3-stage Agent prompting over SSE.
func (s *Server) handleSendChatMessage(w http.ResponseWriter, r *http.Request) {
	threadID := r.PathValue("id")
	ctx := r.Context()

	thread, err := s.store.GetChatThread(ctx, threadID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membaca percakapan")
		return
	}
	if thread == nil {
		writeError(w, http.StatusNotFound, "Percakapan tidak ditemukan")
		return
	}

	var req sendChatRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Payload pesan tidak valid")
		return
	}
	content := strings.TrimSpace(req.Content)
	if content == "" {
		writeError(w, http.StatusBadRequest, "Pesan tidak boleh kosong")
		return
	}
	mode := normalizeChatMode(req.Mode)
	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = thread.Model
	}
	if model == "" {
		model = "muse-auto"
	}

	// Update thread title from first prompt if still default
	title := thread.Title
	if title == "Percakapan Baru" || title == "Agent Task Baru" {
		runes := []rune(content)
		if len(runes) > 48 {
			title = string(runes[:48]) + "..."
		} else {
			title = content
		}
	}
	_ = s.store.UpdateChatThreadMeta(ctx, threadID, title, mode, model)

	userMsg := models.ChatMessage{
		ThreadID: threadID,
		Role:     "user",
		Content:  content,
		Model:    model,
	}
	if err := s.store.AddChatMessage(ctx, &userMsg); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan pesan pengguna")
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "Streaming SSE tidak didukung")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	emit := func(eventName string, data any) {
		b, _ := json.Marshal(data)
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", eventName, b)
		flusher.Flush()
	}

	emit("user_saved", map[string]any{"message": userMsg, "thread_title": title})

	history, _ := s.store.ListChatMessages(ctx, threadID)
	contextPrompt := buildContextualPrompt(history, content)

	if mode == "chat" {
		res, execErr := s.gateway.ExecuteWithFailover(ctx, "web-chat", "chat", model, contextPrompt, func(delta string) {
			emit("delta", map[string]any{"text": delta})
		})
		if execErr != nil {
			emit("error", map[string]any{"error": execErr.Error()})
			return
		}
		assistantMsg := models.ChatMessage{
			ThreadID:      threadID,
			Role:          "assistant",
			Content:       res.ResponseText,
			AccountID:     res.AccountID,
			AccountLabel:  res.AccountLabel,
			Model:         model,
			FailoverCount: res.FailoverCount,
			LatencyMs:     res.LatencyMs,
		}
		_ = s.store.AddChatMessage(ctx, &assistantMsg)
		emit("done", map[string]any{"message": assistantMsg})
		return
	}

	// Autonomous 3-stage Agent Mode: Plan -> Deep Execution -> Final Synthesis
	agentStart := time.Now()
	steps := []models.AgentStep{
		{Step: 1, Title: "Analisis & Rencana Eksekusi", Status: "running"},
		{Step: 2, Title: "Eksekusi Solusi Detail", Status: "running"},
		{Step: 3, Title: "Verifikasi & Ringkasan Akhir", Status: "running"},
	}
	totalFailovers := 0
	lastAccountID := ""
	lastAccountLabel := ""

	// Stage 1: Plan
	emit("agent_step", steps[0])
	planPrompt := fmt.Sprintf("Kamu adalah AI Agent terstruktur. Untuk tugas berikut:\n\n%s\n\nBuatlah rencana kerja singkat dalam 3-5 poin konkret beserta risiko/edge-case yang harus dicek.", contextPrompt)
	res1, err1 := s.gateway.ExecuteWithFailover(ctx, "web-agent", "agent", model, planPrompt, nil)
	if err1 != nil {
		steps[0].Status = "error"
		steps[0].Output = err1.Error()
		emit("agent_step", steps[0])
		emit("error", map[string]any{"error": err1.Error()})
		return
	}
	steps[0].Status = "done"
	steps[0].AccountLabel = res1.AccountLabel
	steps[0].LatencyMs = res1.LatencyMs
	steps[0].Output = res1.ResponseText
	totalFailovers += res1.FailoverCount
	lastAccountID, lastAccountLabel = res1.AccountID, res1.AccountLabel
	emit("agent_step", steps[0])

	// Stage 2: Execute
	emit("agent_step", steps[1])
	execPrompt := fmt.Sprintf("Lanjutkan tugas ini berdasarkan rencana berikut:\n\n[Tugas Asli]\n%s\n\n[Rencana]\n%s\n\nKerjakan detail implementasi / jawaban teknis lengkapnya sekarang.", content, res1.ResponseText)
	res2, err2 := s.gateway.ExecuteWithFailover(ctx, "web-agent", "agent", model, execPrompt, nil)
	if err2 != nil {
		steps[1].Status = "error"
		steps[1].Output = err2.Error()
		emit("agent_step", steps[1])
		emit("error", map[string]any{"error": err2.Error()})
		return
	}
	steps[1].Status = "done"
	steps[1].AccountLabel = res2.AccountLabel
	steps[1].LatencyMs = res2.LatencyMs
	steps[1].Output = res2.ResponseText
	totalFailovers += res2.FailoverCount
	lastAccountID, lastAccountLabel = res2.AccountID, res2.AccountLabel
	emit("agent_step", steps[1])

	// Stage 3: Final Synthesis (streamed live to UI)
	emit("agent_step", steps[2])
	synthPrompt := fmt.Sprintf("Gabungkan hasil kerja Agent berikut menjadi jawaban final yang rapi, langsung dapat dipakai user, lengkap dengan checklist verifikasi singkat:\n\n[Tugas]\n%s\n\n[Hasil Eksekusi]\n%s", content, res2.ResponseText)
	res3, err3 := s.gateway.ExecuteWithFailover(ctx, "web-agent", "agent", model, synthPrompt, func(delta string) {
		emit("delta", map[string]any{"text": delta})
	})
	if err3 != nil {
		steps[2].Status = "error"
		steps[2].Output = err3.Error()
		emit("agent_step", steps[2])
		emit("error", map[string]any{"error": err3.Error()})
		return
	}
	steps[2].Status = "done"
	steps[2].AccountLabel = res3.AccountLabel
	steps[2].LatencyMs = res3.LatencyMs
	steps[2].Output = res3.ResponseText
	totalFailovers += res3.FailoverCount
	lastAccountID, lastAccountLabel = res3.AccountID, res3.AccountLabel
	emit("agent_step", steps[2])

	assistantMsg := models.ChatMessage{
		ThreadID:      threadID,
		Role:          "assistant",
		Content:       res3.ResponseText,
		AccountID:     lastAccountID,
		AccountLabel:  lastAccountLabel,
		Model:         model,
		FailoverCount: totalFailovers,
		LatencyMs:     time.Since(agentStart).Milliseconds(),
		AgentSteps:    steps,
	}
	_ = s.store.AddChatMessage(ctx, &assistantMsg)
	emit("done", map[string]any{"message": assistantMsg})
}

func normalizeChatMode(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), "agent") {
		return "agent"
	}
	return "chat"
}

func buildContextualPrompt(history []models.ChatMessage, latestPrompt string) string {
	// Include last 6 prior turns for continuity without exceeding reasonable context
	if len(history) <= 1 {
		return latestPrompt
	}
	start := 0
	prior := history[:len(history)-1]
	if len(prior) > 6 {
		start = len(prior) - 6
	}
	var b strings.Builder
	b.WriteString("[Riwayat Percakapan Singkat]\n")
	for _, m := range prior[start:] {
		if m.Role == "user" {
			b.WriteString("User: ")
		} else {
			b.WriteString("Assistant: ")
		}
		text := m.Content
		if len(text) > 800 {
			text = text[:800] + "..."
		}
		b.WriteString(text)
		b.WriteString("\n\n")
	}
	b.WriteString("[Pertanyaan / Tugas Terbaru]\n")
	b.WriteString(latestPrompt)
	return b.String()
}
