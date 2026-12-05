package router

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"muse-multi-web/internal/models"

	"github.com/google/uuid"
)

// RequireAPIKey authenticates OpenAI (`Authorization: Bearer ...`) and Anthropic (`x-api-key`) clients.
func (g *Gateway) RequireAPIKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawKey := extractBearerOrXAPIKey(r)
		keyRec, ok := g.VerifyAPIKey(r.Context(), rawKey)
		if !ok {
			writeOpenAIError(w, http.StatusUnauthorized, "API key tidak valid atau tidak ditemukan. Buat key baru di tab 9Router API.", "invalid_api_key")
			return
		}
		g.store.IncrementAPIKeyUsage(r.Context(), keyRec.ID)
		r.Header.Set("X-Internal-Key-Name", keyRec.Name)
		next.ServeHTTP(w, r)
	})
}

// HandleListModels serves GET /v1/models in OpenAI format.
func (g *Gateway) HandleListModels(w http.ResponseWriter, r *http.Request) {
	modelIDs := g.VirtualModels(r.Context())
	now := time.Now().Unix()
	data := make([]map[string]any, 0, len(modelIDs))
	for _, id := range modelIDs {
		data = append(data, map[string]any{
			"id":       id,
			"object":   "model",
			"created":  now,
			"owned_by": "muse-multi-web",
		})
	}
	writeJSONStatus(w, http.StatusOK, map[string]any{
		"object": "list",
		"data":   data,
	})
}

type openAIChatRequest struct {
	Model    string          `json:"model"`
	Messages []OpenAIMessage `json:"messages"`
	Stream   bool            `json:"stream"`
}

// HandleOpenAIChatCompletions serves POST /v1/chat/completions (blocking JSON + SSE stream:true).
func (g *Gateway) HandleOpenAIChatCompletions(w http.ResponseWriter, r *http.Request) {
	var req openAIChatRequest
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 2<<20)).Decode(&req); err != nil {
		writeOpenAIError(w, http.StatusBadRequest, "Payload JSON OpenAI tidak valid", "invalid_request_error")
		return
	}
	if strings.TrimSpace(req.Model) == "" {
		req.Model = "muse-auto"
	}
	prompt := BuildPromptFromOpenAIMessages(req.Messages)
	if prompt == "" {
		writeOpenAIError(w, http.StatusBadRequest, "messages tidak boleh kosong", "invalid_request_error")
		return
	}
	keyName := r.Header.Get("X-Internal-Key-Name")
	compID := "chatcmpl-" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	created := time.Now().Unix()

	if !req.Stream {
		res, err := g.ExecuteWithFailover(r.Context(), keyName, "openai", req.Model, prompt, nil)
		if err != nil {
			writeOpenAIError(w, http.StatusBadGateway, err.Error(), "upstream_error")
			return
		}
		w.Header().Set("X-Muse-Account", res.AccountLabel)
		w.Header().Set("X-Muse-Failover-Count", fmt.Sprintf("%d", res.FailoverCount))
		writeJSONStatus(w, http.StatusOK, map[string]any{
			"id":      compID,
			"object":  "chat.completion",
			"created": created,
			"model":   req.Model,
			"choices": []map[string]any{
				{
					"index":         0,
					"finish_reason": "stop",
					"message": map[string]any{
						"role":    "assistant",
						"content": res.ResponseText,
					},
				},
			},
			"usage": map[string]int{
				"prompt_tokens":     approxTokens(prompt),
				"completion_tokens": approxTokens(res.ResponseText),
				"total_tokens":      approxTokens(prompt) + approxTokens(res.ResponseText),
			},
		})
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeOpenAIError(w, http.StatusInternalServerError, "Streaming tidak didukung", "server_error")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	writeChunk := func(deltaContent string, finishReason any) {
		deltaObj := map[string]any{}
		if deltaContent != "" {
			deltaObj["content"] = deltaContent
		}
		payload := map[string]any{
			"id":      compID,
			"object":  "chat.completion.chunk",
			"created": created,
			"model":   req.Model,
			"choices": []map[string]any{
				{
					"index":         0,
					"delta":         deltaObj,
					"finish_reason": finishReason,
				},
			},
		}
		b, _ := json.Marshal(payload)
		_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
		flusher.Flush()
	}

	// Send initial role chunk
	initPayload, _ := json.Marshal(map[string]any{
		"id": compID, "object": "chat.completion.chunk", "created": created, "model": req.Model,
		"choices": []map[string]any{{"index": 0, "delta": map[string]any{"role": "assistant"}, "finish_reason": nil}},
	})
	_, _ = fmt.Fprintf(w, "data: %s\n\n", initPayload)
	flusher.Flush()

	_, execErr := g.ExecuteWithFailover(r.Context(), keyName, "openai", req.Model, prompt, func(delta string) {
		writeChunk(delta, nil)
	})
	if execErr != nil {
		errChunk, _ := json.Marshal(map[string]any{"error": map[string]any{"message": execErr.Error(), "type": "upstream_error"}})
		_, _ = fmt.Fprintf(w, "data: %s\n\n", errChunk)
	} else {
		writeChunk("", "stop")
	}
	_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	flusher.Flush()
}

type anthropicRequest struct {
	Model     string             `json:"model"`
	System    any                `json:"system"`
	Messages  []AnthropicMessage `json:"messages"`
	MaxTokens int                `json:"max_tokens"`
	Stream    bool               `json:"stream"`
}

// HandleAnthropicMessages serves POST /v1/messages for Claude Code & Anthropic SDK compatibility.
func (g *Gateway) HandleAnthropicMessages(w http.ResponseWriter, r *http.Request) {
	var req anthropicRequest
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 2<<20)).Decode(&req); err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{
			"type":  "error",
			"error": map[string]any{"type": "invalid_request_error", "message": "Payload JSON Anthropic tidak valid"},
		})
		return
	}
	if strings.TrimSpace(req.Model) == "" {
		req.Model = "muse-auto"
	}
	prompt := BuildPromptFromAnthropic(req.System, req.Messages)
	if prompt == "" {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{
			"type":  "error",
			"error": map[string]any{"type": "invalid_request_error", "message": "messages tidak boleh kosong"},
		})
		return
	}
	keyName := r.Header.Get("X-Internal-Key-Name")
	msgID := "msg_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:20]

	if !req.Stream {
		res, err := g.ExecuteWithFailover(r.Context(), keyName, "anthropic", req.Model, prompt, nil)
		if err != nil {
			writeJSONStatus(w, http.StatusBadGateway, map[string]any{
				"type":  "error",
				"error": map[string]any{"type": "api_error", "message": err.Error()},
			})
			return
		}
		w.Header().Set("X-Muse-Account", res.AccountLabel)
		w.Header().Set("X-Muse-Failover-Count", fmt.Sprintf("%d", res.FailoverCount))
		writeJSONStatus(w, http.StatusOK, map[string]any{
			"id":          msgID,
			"type":        "message",
			"role":        "assistant",
			"model":       req.Model,
			"stop_reason": "end_turn",
			"content": []map[string]any{
				{"type": "text", "text": res.ResponseText},
			},
			"usage": map[string]int{
				"input_tokens":  approxTokens(prompt),
				"output_tokens": approxTokens(res.ResponseText),
			},
		})
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"type": "error"})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	sendSSE := func(ev string, data any) {
		b, _ := json.Marshal(data)
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev, b)
		flusher.Flush()
	}

	sendSSE("message_start", map[string]any{
		"type": "message_start",
		"message": map[string]any{
			"id": msgID, "type": "message", "role": "assistant", "model": req.Model, "content": []any{},
		},
	})
	sendSSE("content_block_start", map[string]any{
		"type": "content_block_start", "index": 0, "content_block": map[string]any{"type": "text", "text": ""},
	})

	_, execErr := g.ExecuteWithFailover(r.Context(), keyName, "anthropic", req.Model, prompt, func(delta string) {
		sendSSE("content_block_delta", map[string]any{
			"type":  "content_block_delta",
			"index": 0,
			"delta": map[string]any{"type": "text_delta", "text": delta},
		})
	})

	if execErr != nil {
		sendSSE("error", map[string]any{"type": "error", "error": map[string]any{"type": "api_error", "message": execErr.Error()}})
	} else {
		sendSSE("content_block_stop", map[string]any{"type": "content_block_stop", "index": 0})
		sendSSE("message_delta", map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": "end_turn"}})
		sendSSE("message_stop", map[string]any{"type": "message_stop"})
	}
}

func extractBearerOrXAPIKey(r *http.Request) string {
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); auth != "" {
		if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
			return strings.TrimSpace(auth[7:])
		}
	}
	if xKey := strings.TrimSpace(r.Header.Get("x-api-key")); xKey != "" {
		return xKey
	}
	return ""
}

func writeJSONStatus(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeOpenAIError(w http.ResponseWriter, status int, msg, errType string) {
	writeJSONStatus(w, status, map[string]any{
		"error": map[string]any{
			"message": msg,
			"type":    errType,
		},
	})
}

func approxTokens(s string) int {
	n := len(s) / 4
	if n < 1 && len(s) > 0 {
		return 1
	}
	return n
}

// Compile-time check that models.RouterAPIKey is referenced cleanly.
var _ = models.RouterAPIKey{}
