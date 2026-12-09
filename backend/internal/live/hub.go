// Package live jonli panel uchun WebSocket markazi (REJA.md 10.3): o'zgarish bo'lganda (yoki davriy ravishda)
// panel ma'lumoti bir marta tuziladi va ulangan barcha mijozlarga yuboriladi.
package live

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/rs/zerolog"
)

type client struct {
	conn *websocket.Conn
	send chan []byte
}

type Hub struct {
	Build    func(ctx context.Context) ([]byte, error) // joriy smena panel ma'lumoti (JSON)
	Interval time.Duration
	Log      zerolog.Logger

	mu      sync.Mutex
	clients map[*client]struct{}
	poke    chan struct{}
	last    []byte
	lastAt  time.Time
}

func NewHub(build func(ctx context.Context) ([]byte, error), interval time.Duration, log zerolog.Logger) *Hub {
	if interval < time.Second {
		interval = 5 * time.Second
	}
	return &Hub{Build: build, Interval: interval, Log: log, clients: map[*client]struct{}{}, poke: make(chan struct{}, 1)}
}

// Poke o'zgarish bo'lganini bildiradi (kechiktirilib, jamlab yuboriladi). Nil hub'da hech narsa qilmaydi.
func (h *Hub) Poke() {
	if h == nil {
		return
	}
	select {
	case h.poke <- struct{}{}:
	default:
	}
}

// Clients ulangan mijozlar soni.
func (h *Hub) Clients() int { return h.count() }

func (h *Hub) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

// Run o'zgarish yoki davriy vaqt bo'yicha ma'lumotni tuzib, mijozlarga yuboradi (ctx bekor bo'lguncha).
func (h *Hub) Run(ctx context.Context) {
	t := time.NewTicker(h.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-h.poke:
			// o'zgarishlarni jamlash (tranzaksiya commit bo'lishini ham kutadi)
			select {
			case <-time.After(300 * time.Millisecond):
			case <-ctx.Done():
				return
			}
			select {
			case <-h.poke:
			default:
			}
		case <-t.C:
		}
		if h.count() == 0 {
			continue
		}
		h.broadcast(ctx)
	}
}

func (h *Hub) broadcast(ctx context.Context) {
	data, err := h.Build(ctx)
	if err != nil {
		h.Log.Warn().Err(err).Msg("panel ma'lumotini tuzib bo'lmadi")
		return
	}
	h.mu.Lock()
	h.last, h.lastAt = data, time.Now()
	for c := range h.clients {
		select {
		case c.send <- data:
		default: // sekin mijoz: eng so'nggi xabar baribir keyingisi bilan keladi
		}
	}
	h.mu.Unlock()
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1 << 16,
	CheckOrigin:     func(r *http.Request) bool { return true }, // faqat lokal tarmoq; kirish tokenga bog'langan
}

// Serve mijozni ulaydi: darhol joriy holatni yuboradi, keyin o'zgarishlarni uzatadi.
func (h *Hub) Serve(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c := &client{conn: conn, send: make(chan []byte, 4)}
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()

	// yangi mijozga yaqinda tuzilgan ma'lumot beriladi (ko'p mijoz birdan ulanganda bazani qiynamaslik uchun)
	h.mu.Lock()
	cached, fresh := h.last, time.Since(h.lastAt) < 2*time.Second
	h.mu.Unlock()
	if fresh && cached != nil {
		c.send <- cached
	} else if first, err := h.Build(r.Context()); err == nil {
		c.send <- first
	}

	done := make(chan struct{})
	go func() { // o'qish: ping/pong va yopilishni aniqlash
		defer close(done)
		conn.SetReadLimit(1024)
		_ = conn.SetReadDeadline(time.Now().Add(70 * time.Second))
		conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(70 * time.Second)) })
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
			_ = conn.SetReadDeadline(time.Now().Add(70 * time.Second))
		}
	}()

	ping := time.NewTicker(25 * time.Second)
	defer func() {
		ping.Stop()
		h.mu.Lock()
		delete(h.clients, c)
		h.mu.Unlock()
		_ = conn.Close()
	}()
	for {
		select {
		case msg := <-c.send:
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ping.C:
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		case <-done:
			return
		}
	}
}
