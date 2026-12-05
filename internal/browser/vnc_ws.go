package browser

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// VNCWebSocketHandler bridges authenticated noVNC WebSocket traffic to local x11vnc (127.0.0.1:5900).
func (m *Manager) VNCWebSocketHandler() http.Handler {
	upgrader := websocket.Upgrader{
		ReadBufferSize:  32 * 1024,
		WriteBufferSize: 32 * 1024,
		Subprotocols:    []string{"binary"},
		CheckOrigin: func(r *http.Request) bool {
			origin := strings.TrimSpace(r.Header.Get("Origin"))
			if origin == "" {
				return true
			}
			u, err := url.Parse(origin)
			return err == nil && strings.EqualFold(u.Host, r.Host)
		},
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !m.vncAvailable {
			http.Error(w, "VNC unavailable", http.StatusServiceUnavailable)
			return
		}

		wsConn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = wsConn.Close() }()

		tcpConn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", interactiveVNCPort), 5*time.Second)
		if err != nil {
			return
		}
		defer func() { _ = tcpConn.Close() }()

		m.TouchActivity()
		errCh := make(chan error, 2)

		// WebSocket -> x11vnc TCP
		go func() {
			for {
				msgType, data, readErr := wsConn.ReadMessage()
				if readErr != nil {
					errCh <- readErr
					return
				}
				if msgType == websocket.BinaryMessage || msgType == websocket.TextMessage {
					m.TouchActivity()
					if _, writeErr := tcpConn.Write(data); writeErr != nil {
						errCh <- writeErr
						return
					}
				}
			}
		}()

		// x11vnc TCP -> WebSocket
		go func() {
			buf := make([]byte, 32*1024)
			for {
				n, readErr := tcpConn.Read(buf)
				if n > 0 {
					if writeErr := wsConn.WriteMessage(websocket.BinaryMessage, buf[:n]); writeErr != nil {
						errCh <- writeErr
						return
					}
				}
				if readErr != nil {
					if readErr != io.EOF {
						errCh <- readErr
					} else {
						errCh <- io.EOF
					}
					return
				}
			}
		}()

		<-errCh
	})
}
