package websocket

import (
	"encoding/json"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

type EventEnvelope struct {
	Event     string         `json:"event"`
	Network   string         `json:"network"`
	WalletID  string         `json:"wallet_id,omitempty"`
	Seq       int64          `json:"seq"`
	Timestamp string         `json:"timestamp"`
	Data      map[string]any `json:"data"`
}

type clientSub struct {
	conn     *websocket.Conn
	walletID string
	network  string
	send     chan []byte
}

type Hub struct {
	mu       sync.RWMutex
	clients  map[*clientSub]struct{}
	upgrader websocket.Upgrader
	seq      atomic.Int64
}

func NewHub(allowedOrigin string) *Hub {
	return &Hub{
		clients: make(map[*clientSub]struct{}),
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 4096,
			CheckOrigin: func(r *http.Request) bool {
				if allowedOrigin == "" || allowedOrigin == "*" {
					return true
				}
				origin := r.Header.Get("Origin")
				return origin == "" || origin == allowedOrigin
			},
		},
	}
}

func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	walletID := r.URL.Query().Get("wallet_id")
	network := r.URL.Query().Get("network")
	if network == "" {
		network = "regtest"
	}

	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	sub := &clientSub{
		conn:     conn,
		walletID: walletID,
		network:  network,
		send:     make(chan []byte, 64),
	}

	h.mu.Lock()
	h.clients[sub] = struct{}{}
	h.mu.Unlock()

	go h.writePump(sub)
	go h.readPump(sub)
}

func (h *Hub) Broadcast(evt EventEnvelope) {
	evt.Seq = h.seq.Add(1)
	if evt.Timestamp == "" {
		evt.Timestamp = time.Now().UTC().Format(time.RFC3339)
	}
	payload, err := json.Marshal(evt)
	if err != nil {
		return
	}

	h.mu.RLock()
	defer h.mu.RUnlock()
	for sub := range h.clients {
		if sub.network != evt.Network {
			continue
		}
		if evt.WalletID != "" && sub.walletID != "" && sub.walletID != evt.WalletID {
			continue
		}
		select {
		case sub.send <- payload:
		default:
			// Slow consumer; drop oldest frame cleanly without blocking broadcaster.
		}
	}
}

func (h *Hub) removeClient(sub *clientSub) {
	h.mu.Lock()
	if _, exists := h.clients[sub]; exists {
		delete(h.clients, sub)
		close(sub.send)
	}
	h.mu.Unlock()
	_ = sub.conn.Close()
}

func (h *Hub) readPump(sub *clientSub) {
	defer h.removeClient(sub)
	_ = sub.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	sub.conn.SetPongHandler(func(string) error {
		return sub.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	})

	for {
		_, msg, err := sub.conn.ReadMessage()
		if err != nil {
			return
		}
		_ = sub.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		var ping struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(msg, &ping) == nil && ping.Type == "ping" {
			select {
			case sub.send <- []byte(`{"type":"pong"}`):
			default:
			}
		}
	}
}

func (h *Hub) writePump(sub *clientSub) {
	ticker := time.NewTicker(25 * time.Second)
	defer func() {
		ticker.Stop()
		h.removeClient(sub)
	}()

	for {
		select {
		case msg, ok := <-sub.send:
			_ = sub.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				_ = sub.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := sub.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = sub.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := sub.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
