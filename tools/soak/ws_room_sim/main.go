package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type authResp struct {
	RoomCode string `json:"room_code"`
	Token    string `json:"token"`
}

type clientSim struct {
	name    string
	token   string
	baseWS  string
	lastSeq int64
	resume  string
	mu      sync.Mutex
	conn    *websocket.Conn
}

func main() {
	var (
		baseURL   = flag.String("base", "http://localhost:8080", "api base")
		servicePw = flag.String("service-pass", envOr("SERVICE_PASSWORD_RAW", "change-me-strong-service-password"), "service password")
		roomPw    = flag.String("room-pass", "demo-room-pass", "room password")
		clientsN  = flag.Int("clients", 5, "number of simulated clients")
		duration  = flag.Duration("duration", 10*time.Minute, "test duration")
	)
	flag.Parse()

	if *clientsN < 2 {
		log.Fatal("clients must be >= 2")
	}

	host, err := createRoom(*baseURL, *servicePw, *roomPw, "host")
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("created room code=%s", host.RoomCode)

	clients := make([]*clientSim, 0, *clientsN)
	clients = append(clients, &clientSim{name: "host", token: host.Token, baseWS: wsBase(*baseURL)})
	for i := 2; i <= *clientsN; i++ {
		jr, err := joinRoom(*baseURL, *servicePw, *roomPw, host.RoomCode, fmt.Sprintf("u%d", i))
		if err != nil {
			log.Fatal(err)
		}
		clients = append(clients, &clientSim{name: fmt.Sprintf("u%d", i), token: jr.Token, baseWS: wsBase(*baseURL)})
	}

	var wg sync.WaitGroup
	stop := time.After(*duration)
	for _, c := range clients {
		wg.Add(1)
		go func(cc *clientSim) {
			defer wg.Done()
			cc.run(stop)
		}(c)
	}

	wg.Wait()
	log.Printf("simulation complete")
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func (c *clientSim) run(stop <-chan time.Time) {
	ticker := time.NewTicker(20 * time.Second)
	reconnectTicker := time.NewTicker(time.Duration(30+rand.Intn(40)) * time.Second)
	defer ticker.Stop()
	defer reconnectTicker.Stop()

	if err := c.connect(); err != nil {
		log.Printf("%s connect error: %v", c.name, err)
		return
	}

	for {
		select {
		case <-stop:
			c.close()
			return
		case <-ticker.C:
			_ = c.send(map[string]any{"type": "client.heartbeat"})
		case <-reconnectTicker.C:
			c.close()
			time.Sleep(500 * time.Millisecond)
			_ = c.connect()
		}
	}
}

func (c *clientSim) connect() error {
	u := fmt.Sprintf("%s/ws?token=%s", c.baseWS, url.QueryEscape(c.token))
	conn, _, err := websocket.DefaultDialer.Dial(u, nil)
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.conn = conn
	last := c.lastSeq
	c.mu.Unlock()

	c.mu.Lock()
	resume := c.resume
	c.mu.Unlock()
	if last > 0 && resume != "" {
		_ = c.send(map[string]any{"type": "client.resume", "payload": map[string]any{"last_seq": last, "resume_token": resume}})
	}

	go c.readLoop(conn)
	return nil
}

func (c *clientSim) readLoop(conn *websocket.Conn) {
	defer conn.Close()
	for {
		_, b, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var msg map[string]any
		if json.Unmarshal(b, &msg) == nil {
			if typ, _ := msg["type"].(string); typ == "server.welcome" || typ == "room.resume.accepted" {
				if payload, ok := msg["payload"].(map[string]any); ok {
					if tok, ok := payload["resume_token"].(string); ok && tok != "" {
						c.mu.Lock()
						c.resume = tok
						c.mu.Unlock()
					}
				}
			}
			if seqRaw, ok := msg["seq"].(float64); ok {
				c.mu.Lock()
				if int64(seqRaw) > c.lastSeq {
					c.lastSeq = int64(seqRaw)
				}
				c.mu.Unlock()
			}
		}
	}
}

func (c *clientSim) send(v map[string]any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return fmt.Errorf("no conn")
	}
	return c.conn.WriteJSON(v)
}

func (c *clientSim) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
	}
}

func createRoom(base, servicePass, roomPass, name string) (authResp, error) {
	body := map[string]any{"name": name, "room_password": roomPass, "service_password": servicePass}
	return postAuth(base+"/api/v1/rooms", body)
}

func joinRoom(base, servicePass, roomPass, code, name string) (authResp, error) {
	body := map[string]any{"name": name, "code": code, "room_password": roomPass, "service_password": servicePass}
	return postAuth(base+"/api/v1/rooms/join", body)
}

func postAuth(u string, body map[string]any) (authResp, error) {
	var out authResp
	b, _ := json.Marshal(body)
	resp, err := http.Post(u, "application/json", bytes.NewReader(b))
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return out, fmt.Errorf("http %d", resp.StatusCode)
	}
	err = json.NewDecoder(resp.Body).Decode(&out)
	return out, err
}

func wsBase(api string) string {
	if len(api) >= 5 && api[:5] == "https" {
		return "wss" + api[5:]
	}
	return "ws" + api[4:]
}
