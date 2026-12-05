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

type cdpResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// CDPClient maintains a single DevTools WebSocket session for injecting ObserverScript,
// driving Muse prompts, and emulating viewports (Desktop / iPhone 13).
type CDPClient struct {
	conn      *websocket.Conn
	writeMu   sync.Mutex
	pendingMu sync.Mutex
	pending   map[int64]chan cdpResponse
	nextID    atomic.Int64
	done      chan struct{}
}

// Attach connects to a Chromium page WebSocket debugger URL, installs the Muse observer binding
// after Page.loadEventFired, and streams events.
func Attach(ctx context.Context, wsURL string, onEvent func(BridgeEvent)) (*CDPClient, error) {
	dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	conn, _, err := dialer.DialContext(ctx, wsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("cdp dial: %w", err)
	}

	c := &CDPClient{
		conn:    conn,
		pending: make(map[int64]chan cdpResponse),
		done:    make(chan struct{}),
	}

	go c.readLoop(onEvent)

	_ = c.sendCommand("Page.enable", nil)
	_ = c.sendCommand("Runtime.enable", nil)
	_ = c.sendCommand("Runtime.addBinding", map[string]any{"name": "MuseWebBridge"})
	_ = c.Evaluate(ctx, ObserverScript)

	return c, nil
}

// Evaluate runs a JavaScript expression in the attached page without waiting for return value.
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

// EvaluateString executes JS (awaiting promises) and returns its stringified JSON/scalar value.
func (c *CDPClient) EvaluateString(ctx context.Context, expr string) (string, error) {
	if c == nil {
		return "", errors.New("cdp client is nil")
	}
	res, err := c.callCommand(ctx, "Runtime.evaluate", map[string]any{
		"expression":    expr,
		"awaitPromise":  true,
		"returnByValue": true,
	})
	if err != nil {
		return "", err
	}
	var evalOut struct {
		Result struct {
			Type  string `json:"type"`
			Value any    `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(res, &evalOut); err != nil {
		return "", err
	}
	if evalOut.ExceptionDetails != nil {
		return "", fmt.Errorf("js exception: %s", evalOut.ExceptionDetails.Text)
	}
	if evalOut.Result.Value == nil {
		return "", nil
	}
	switch v := evalOut.Result.Value.(type) {
	case string:
		return v, nil
	default:
		b, _ := json.Marshal(v)
		return string(b), nil
	}
}

// SetMobileViewport toggles iPhone 13 (390x844, DPR=2, touch) device emulation via CDP.
func (c *CDPClient) SetMobileViewport(ctx context.Context, enable bool) error {
	if c == nil {
		return errors.New("cdp client is nil")
	}
	if !enable {
		_, err := c.callCommand(ctx, "Emulation.clearDeviceMetricsOverride", nil)
		return err
	}
	_, err := c.callCommand(ctx, "Emulation.setDeviceMetricsOverride", map[string]any{
		"width":             390,
		"height":            844,
		"deviceScaleFactor": 2,
		"mobile":            true,
	})
	return err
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

func (c *CDPClient) callCommand(ctx context.Context, method string, params map[string]any) (json.RawMessage, error) {
	id := c.nextID.Add(1)
	ch := make(chan cdpResponse, 1)
	c.pendingMu.Lock()
	c.pending[id] = ch
	c.pendingMu.Unlock()

	defer func() {
		c.pendingMu.Lock()
		delete(c.pending, id)
		c.pendingMu.Unlock()
	}()

	msg := map[string]any{
		"id":     id,
		"method": method,
	}
	if params != nil {
		msg["params"] = params
	}
	c.writeMu.Lock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	writeErr := c.conn.WriteJSON(msg)
	c.writeMu.Unlock()
	if writeErr != nil {
		return nil, writeErr
	}

	select {
	case resp := <-ch:
		if resp.Error != nil {
			return nil, fmt.Errorf("cdp error %d: %s", resp.Error.Code, resp.Error.Message)
		}
		return resp.Result, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.done:
		return nil, errors.New("cdp connection closed")
	}
}

type cdpEnvelope struct {
	ID     int64           `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type bindingCalledParams struct {
	Name    string `json:"name"`
	Payload string `json:"payload"`
}

func (c *CDPClient) readLoop(onEvent func(BridgeEvent)) {
	defer func() {
		close(c.done)
		c.pendingMu.Lock()
		for id, ch := range c.pending {
			close(ch)
			delete(c.pending, id)
		}
		c.pendingMu.Unlock()
	}()

	for {
		_, raw, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		var env cdpEnvelope
		if json.Unmarshal(raw, &env) != nil {
			continue
		}
		if env.ID > 0 {
			c.pendingMu.Lock()
			ch, ok := c.pending[env.ID]
			c.pendingMu.Unlock()
			if ok {
				select {
				case ch <- cdpResponse{Result: env.Result, Error: env.Error}:
				default:
				}
			}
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
