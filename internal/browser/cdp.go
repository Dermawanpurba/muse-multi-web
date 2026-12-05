package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"muse-multi-web/internal/models"

	"github.com/gorilla/websocket"
)

// BridgeEvent represents a decoded event sent from ObserverScript via Runtime.bindingCalled.
type BridgeEvent struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// UsageEventPayload matches the JSON sent when Type == "usage".
type UsageEventPayload struct {
	Quota    models.UsageQuota `json:"quota"`
	IsManual bool              `json:"is_manual"`
}

// SessionEventPayload matches the JSON sent when Type == "session".
type SessionEventPayload struct {
	VMState string `json:"vm_state"`
	VMName  string `json:"vm_name"`
	Expired bool   `json:"expired"`
}

// IdentityEventPayload matches the JSON sent when Type == "identity".
type IdentityEventPayload struct {
	Name string `json:"name"`
}

// ApprovalsEventPayload matches the JSON sent when Type == "approvals".
type ApprovalsEventPayload struct {
	Count int `json:"count"`
}

// TasksEventPayload matches the JSON sent when Type == "tasks".
type TasksEventPayload struct {
	Tasks []string `json:"tasks"`
}

// SyncFailedPayload matches the JSON sent when Type == "sync_failed".
type SyncFailedPayload struct {
	Reason string `json:"reason"`
}

// PageTargetInfo describes the active page target from Chromium DevTools HTTP /json/list.
type PageTargetInfo struct {
	URL                  string `json:"url"`
	Title                string `json:"title"`
	Type                 string `json:"type"`
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

// ParseBridgeMessage parses raw JSON emitted by window.MuseWebBridge(...).
func ParseBridgeMessage(raw string) (*BridgeEvent, error) {
	var ev BridgeEvent
	if err := json.Unmarshal([]byte(raw), &ev); err != nil {
		return nil, err
	}
	if strings.TrimSpace(ev.Type) == "" {
		return nil, errors.New("empty bridge event type")
	}
	return &ev, nil
}

// GetPageTargetInfo returns the first page target metadata (URL, title, WS debugger URL).
func GetPageTargetInfo(ctx context.Context, port int) (*PageTargetInfo, error) {
	endpoint := fmt.Sprintf("http://127.0.0.1:%d/json/list", port)
	client := &http.Client{Timeout: 2 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()

	var targets []PageTargetInfo
	if err := json.Unmarshal(body, &targets); err != nil {
		return nil, err
	}
	for _, t := range targets {
		if t.Type == "page" && t.WebSocketDebuggerURL != "" {
			return &t, nil
		}
	}
	return nil, errors.New("no page target found")
}

// WaitForPageTarget polls Chromium's local DevTools HTTP endpoint on 127.0.0.1 until a page target is ready.
func WaitForPageTarget(ctx context.Context, port int) (string, error) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()

	for {
		if info, err := GetPageTargetInfo(ctx, port); err == nil && info.WebSocketDebuggerURL != "" {
			return info.WebSocketDebuggerURL, nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-ticker.C:
		}
	}
}

// CDPClient maintains a single DevTools WebSocket session for injecting ObserverScript and invoking JS.
type CDPClient struct {
	conn    *websocket.Conn
	writeMu sync.Mutex
	nextID  atomic.Int64
	done    chan struct{}
}

// Attach connects to a Chromium page WebSocket debugger URL, installs the Muse observer binding
// after Page.loadEventFired (without interfering with initial hydration), and streams events.
func Attach(ctx context.Context, wsURL string, onEvent func(BridgeEvent)) (*CDPClient, error) {
	dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	conn, _, err := dialer.DialContext(ctx, wsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("cdp dial: %w", err)
	}

	c := &CDPClient{
		conn: conn,
		done: make(chan struct{}),
	}

	go c.readLoop(onEvent)

	_ = c.sendCommand("Page.enable", nil)
	_ = c.sendCommand("Runtime.enable", nil)
	_ = c.sendCommand("Runtime.addBinding", map[string]any{"name": "MuseWebBridge"})
	// Inject on current document if already loaded (ObserverScript guards against double bootstrap & non-muse hosts)
	_ = c.Evaluate(ctx, ObserverScript)

	return c, nil
}

// Evaluate runs a JavaScript expression in the attached page.
func (c *CDPClient) Evaluate(_ context.Context, expr string) error {
	if c == nil {
		return errors.New("cdp client is nil")
	}
	return c.sendCommand("Runtime.evaluate", map[string]any{
		"expression":    expr,
		"awaitPromise":  false,
		"returnByValue": false,
	})
}

// Navigate instructs Chromium to navigate the active page to targetURL.
func (c *CDPClient) Navigate(_ context.Context, targetURL string) error {
	if c == nil {
		return errors.New("cdp client is nil")
	}
	return c.sendCommand("Page.navigate", map[string]any{
		"url": targetURL,
	})
}

// Close closes the CDP WebSocket connection.
func (c *CDPClient) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

// Done returns a channel closed when the CDP connection terminates.
func (c *CDPClient) Done() <-chan struct{} {
	return c.done
}

func (c *CDPClient) sendCommand(method string, params map[string]any) error {
	id := c.nextID.Add(1)
	msg := map[string]any{
		"id":     id,
		"method": method,
	}
	if params != nil {
		msg["params"] = params
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	return c.conn.WriteJSON(msg)
}

type cdpEnvelope struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type bindingCalledParams struct {
	Name    string `json:"name"`
	Payload string `json:"payload"`
}

func (c *CDPClient) readLoop(onEvent func(BridgeEvent)) {
	defer close(c.done)
	for {
		_, raw, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		var env cdpEnvelope
		if json.Unmarshal(raw, &env) != nil {
			continue
		}
		if env.Method == "Runtime.bindingCalled" {
			var bp bindingCalledParams
			if json.Unmarshal(env.Params, &bp) == nil && bp.Name == "MuseWebBridge" {
				if ev, parseErr := ParseBridgeMessage(bp.Payload); parseErr == nil && onEvent != nil {
					onEvent(*ev)
				}
			}
		} else if env.Method == "Page.loadEventFired" {
			_ = c.sendCommand("Runtime.evaluate", map[string]any{
				"expression": ObserverScript,
			})
		}
	}
}
