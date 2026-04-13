package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

type Envelope struct {
	Type     string         `json:"type"`
	Seq      int64          `json:"seq,omitempty"`
	TS       int64          `json:"ts,omitempty"`
	RoomCode string         `json:"room_code,omitempty"`
	GuestID  string         `json:"guest_id,omitempty"`
	Payload  map[string]any `json:"payload,omitempty"`
}

type EventSequencer interface {
	NextEventSeq(roomCode string) (int64, error)
}

type Hub struct {
	mu            sync.RWMutex
	byRoom        map[string]map[string]*Client
	historyByRoom map[string][]Envelope
	upgrader      websocket.Upgrader
	sequencer     EventSequencer
	onSignal      func(roomCode, fromGuestID, typ string, payload map[string]any)
	onDisconnect  func(roomCode, guestID string)
	onConnect     func(roomCode, guestID string)
	onResume      func(roomCode, guestID, resumeToken string, lastSeq int64) (bool, string)
	onReplay      func(roomCode, guestID string, replayed int, gap int64)
}

type Client struct {
	roomCode     string
	guestID      string
	connectionID string
	lastSeq      int64
	conn         *websocket.Conn
	send         chan Envelope
	hub          *Hub
}

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = 20 * time.Second
	maxMessageSize = 1 << 20
)

func NewHub(
	sequencer EventSequencer,
	onDisconnect func(roomCode, guestID string),
	onSignal func(roomCode, fromGuestID, typ string, payload map[string]any),
	onConnect func(roomCode, guestID string),
	onResume func(roomCode, guestID, resumeToken string, lastSeq int64) (bool, string),
	onReplay func(roomCode, guestID string, replayed int, gap int64),
	allowedOrigins []string,
) *Hub {
	allowed := make(map[string]struct{}, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		allowed[strings.TrimSpace(strings.ToLower(origin))] = struct{}{}
	}
	return &Hub{
		byRoom:        map[string]map[string]*Client{},
		historyByRoom: map[string][]Envelope{},
		sequencer:     sequencer,
		onDisconnect:  onDisconnect,
		onSignal:      onSignal,
		onConnect:     onConnect,
		onResume:      onResume,
		onReplay:      onReplay,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			CheckOrigin: func(r *http.Request) bool {
				if len(allowed) == 0 {
					return false
				}
				origin := strings.TrimSpace(strings.ToLower(r.Header.Get("Origin")))
				if origin == "" {
					// Non-browser clients (soak/smoke tools) may not send Origin.
					return true
				}
				if _, ok := allowed[origin]; ok {
					return true
				}
				u, err := url.Parse(origin)
				if err != nil {
					return false
				}
				sanitized := strings.ToLower(u.Scheme + "://" + u.Host)
				_, ok := allowed[sanitized]
				return ok
			},
		},
	}
}

func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request, roomCode, guestID string, welcomePayload map[string]any) error {
	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return err
	}
	client := &Client{roomCode: roomCode, guestID: guestID, connectionID: uuid.NewString(), conn: conn, send: make(chan Envelope, 64), hub: h}
	h.register(client)
	if h.onConnect != nil {
		h.onConnect(roomCode, guestID)
	}
	client.send <- Envelope{
		Type:     "server.welcome",
		TS:       time.Now().UTC().UnixMilli(),
		RoomCode: roomCode,
		GuestID:  guestID,
		Payload:  mergeMap(map[string]any{"connection_id": client.connectionID}, welcomePayload),
	}
	go client.writePump()
	client.readPump()
	return nil
}

func (h *Hub) register(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.byRoom[c.roomCode]; !ok {
		h.byRoom[c.roomCode] = map[string]*Client{}
	}
	h.byRoom[c.roomCode][c.guestID] = c
}

func (h *Hub) unregister(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if room, ok := h.byRoom[c.roomCode]; ok {
		delete(room, c.guestID)
		if len(room) == 0 {
			delete(h.byRoom, c.roomCode)
		}
	}
	if h.onDisconnect != nil {
		h.onDisconnect(c.roomCode, c.guestID)
	}
}

func (h *Hub) Broadcast(ctx context.Context, roomCode string, env Envelope) {
	seq, err := h.sequencer.NextEventSeq(roomCode)
	if err == nil {
		env.Seq = seq
	}
	if env.TS == 0 {
		env.TS = time.Now().UTC().UnixMilli()
	}
	h.appendHistory(roomCode, env)
	h.mu.RLock()
	clients := h.byRoom[roomCode]
	h.mu.RUnlock()
	for _, c := range clients {
		select {
		case c.send <- env:
		default:
			log.Printf("dropping event for slow client %s", c.guestID)
		}
	}
	_ = ctx
}

func (h *Hub) SendTo(roomCode, guestID string, env Envelope) {
	if env.TS == 0 {
		env.TS = time.Now().UTC().UnixMilli()
	}
	h.mu.RLock()
	roomClients := h.byRoom[roomCode]
	var c *Client
	if roomClients != nil {
		c = roomClients[guestID]
	}
	h.mu.RUnlock()
	if c == nil {
		return
	}
	select {
	case c.send <- env:
	default:
	}
}

func (c *Client) readPump() {
	defer func() {
		c.hub.unregister(c)
		_ = c.conn.Close()
	}()
	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})
	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("ws read err: %v", err)
			}
			break
		}
		var env Envelope
		if err := json.Unmarshal(data, &env); err != nil {
			continue
		}
		c.handleIncoming(env)
	}
}

func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
	}()
	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteJSON(msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func (c *Client) handleIncoming(env Envelope) {
	if env.Payload == nil {
		env.Payload = map[string]any{}
	}
	switch env.Type {
	case "client.resume":
		if lastRaw, ok := env.Payload["last_seq"].(float64); ok {
			c.lastSeq = int64(lastRaw)
		}
		resumeToken, _ := env.Payload["resume_token"].(string)
		if resumeToken == "" {
			c.hub.SendTo(c.roomCode, c.guestID, Envelope{Type: "room.resume.rejected", RoomCode: c.roomCode, GuestID: c.guestID, Payload: map[string]any{"reason": "missing resume_token"}})
			return
		}
		var ok bool
		var nextResumeToken string
		if c.hub.onResume != nil {
			ok, nextResumeToken = c.hub.onResume(c.roomCode, c.guestID, resumeToken, c.lastSeq)
		}
		if !ok {
			c.hub.SendTo(c.roomCode, c.guestID, Envelope{Type: "room.resume.rejected", RoomCode: c.roomCode, GuestID: c.guestID, Payload: map[string]any{"reason": "invalid resume token"}})
			return
		}
		c.hub.replayFrom(c, c.lastSeq)
		c.hub.SendTo(c.roomCode, c.guestID, Envelope{Type: "room.resume.accepted", RoomCode: c.roomCode, GuestID: c.guestID, Payload: map[string]any{"resume_ok": true, "resume_token": nextResumeToken}})
	case "client.heartbeat":
		c.hub.SendTo(c.roomCode, c.guestID, Envelope{Type: "server.heartbeat.ack", RoomCode: c.roomCode, GuestID: c.guestID, Payload: map[string]any{"ts": time.Now().UnixMilli()}})
	case "chat.message.created", "media.screen.started", "media.screen.stopped", "media.track.updated":
		env.RoomCode = c.roomCode
		env.GuestID = c.guestID
		c.hub.Broadcast(context.Background(), c.roomCode, env)
	case "signal.offer", "signal.answer", "signal.ice":
		target, ok := env.Payload["target_guest_id"].(string)
		if !ok || target == "" {
			return
		}
		if target == "sfu" && c.hub.onSignal != nil {
			c.hub.onSignal(c.roomCode, c.guestID, env.Type, env.Payload)
			return
		}
		env.RoomCode = c.roomCode
		env.GuestID = c.guestID
		c.hub.SendTo(c.roomCode, target, env)
	default:
		c.hub.SendTo(c.roomCode, c.guestID, Envelope{Type: "error", Payload: map[string]any{"message": "unknown event"}})
	}
}

func (h *Hub) CloseRoom(roomCode string) {
	h.mu.Lock()
	clients := h.byRoom[roomCode]
	delete(h.byRoom, roomCode)
	delete(h.historyByRoom, roomCode)
	h.mu.Unlock()
	for _, c := range clients {
		safeSend(c.send, Envelope{Type: "room.closed", RoomCode: roomCode, TS: time.Now().UTC().UnixMilli()})
		_ = c.conn.Close()
	}
}

func (h *Hub) EnsureConnected(roomCode, guestID string) error {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.byRoom[roomCode] == nil || h.byRoom[roomCode][guestID] == nil {
		return errors.New("not connected")
	}
	return nil
}

func (h *Hub) appendHistory(roomCode string, env Envelope) {
	h.mu.Lock()
	defer h.mu.Unlock()
	history := append(h.historyByRoom[roomCode], env)
	if len(history) > 500 {
		history = history[len(history)-500:]
	}
	h.historyByRoom[roomCode] = history
}

func (h *Hub) replayFrom(c *Client, lastSeq int64) {
	h.mu.RLock()
	history := append([]Envelope(nil), h.historyByRoom[c.roomCode]...)
	h.mu.RUnlock()
	replayed := 0
	var gap int64
	if len(history) > 0 {
		gap = history[len(history)-1].Seq - lastSeq
		if gap < 0 {
			gap = 0
		}
	}
	for _, event := range history {
		if event.Seq <= lastSeq {
			continue
		}
		select {
		case c.send <- event:
			replayed++
		default:
			if h.onReplay != nil {
				h.onReplay(c.roomCode, c.guestID, replayed, gap)
			}
			return
		}
	}
	if h.onReplay != nil {
		h.onReplay(c.roomCode, c.guestID, replayed, gap)
	}
}

func mergeMap(base map[string]any, extra map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

func safeSend(ch chan Envelope, env Envelope) {
	defer func() {
		_ = recover()
	}()
	select {
	case ch <- env:
	default:
	}
}
