package ws

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/AmarKhoirudin/waha-go/internal/models"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 4096,
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

type client struct {
	conn     *websocket.Conn
	session  string          // "*" or specific session name
	events   map[string]bool // empty or "*" => all events
	send     chan []byte
	closeMu  sync.Once
}

type Hub struct {
	mu      sync.RWMutex
	clients map[*client]struct{}
}

func NewHub() *Hub {
	return &Hub{
		clients: make(map[*client]struct{}),
	}
}

// ServeWS upgrades an HTTP connection to WAHA-compatible WebSocket event stream.
// Query params:
//   - session: session name or "*" (default "*")
//   - events: repeated or comma-separated event names, e.g. ?events=message&events=session.status (default "*")
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	sessionFilter := r.URL.Query().Get("session")
	if sessionFilter == "" {
		sessionFilter = "*"
	}

	eventSet := make(map[string]bool)
	for _, ev := range r.URL.Query()["events"] {
		if ev != "" {
			eventSet[ev] = true
		}
	}

	c := &client{
		conn:    conn,
		session: sessionFilter,
		events:  eventSet,
		send:    make(chan []byte, 64),
	}

	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()

	go h.writePump(c)
	go h.readPump(c)
}

func (h *Hub) Broadcast(evt models.WAHAWebhookEvent) {
	data, err := json.Marshal(evt)
	if err != nil {
		return
	}

	h.mu.RLock()
	defer h.mu.RUnlock()

	for c := range h.clients {
		if !c.matches(evt.Session, evt.Event) {
			continue
		}
		select {
		case c.send <- data:
		default:
			// Slow consumer: drop event rather than blocking engine
		}
	}
}

func (h *Hub) ClientCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

func (c *client) matches(session, event string) bool {
	if c.session != "*" && c.session != "" && c.session != session {
		return false
	}
	if len(c.events) == 0 || c.events["*"] {
		return true
	}
	return c.events[event]
}

func (h *Hub) remove(c *client) {
	h.mu.Lock()
	delete(h.clients, c)
	h.mu.Unlock()
	c.closeMu.Do(func() {
		close(c.send)
		_ = c.conn.Close()
	})
}

func (h *Hub) writePump(c *client) {
	ticker := time.NewTicker(30 * time.Second)
	defer func() {
		ticker.Stop()
		h.remove(c)
	}()

	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func (h *Hub) readPump(c *client) {
	defer h.remove(c)
	c.conn.SetReadLimit(64 * 1024)
	_ = c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	c.conn.SetPongHandler(func(string) error {
		_ = c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})
	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			return
		}
	}
}
