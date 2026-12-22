package game

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 4096,
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

type Client struct {
	PlayerID string
	Conn     *websocket.Conn
	Send     chan []byte
	closeOnce sync.Once
}

func (c *Client) Close() {
	c.closeOnce.Do(func() {
		close(c.Send)
		_ = c.Conn.Close()
	})
}

func ServeWS(engine *Engine, w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("ws upgrade error: %v", err)
		return
	}

	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		name = "Guest"
	}
	if len([]rune(name)) > 16 {
		name = string([]rune(name)[:16])
	}

	client := &Client{
		Conn: conn,
		Send: make(chan []byte, 32),
	}

	playerID := engine.JoinHuman(name, client)
	client.PlayerID = playerID

	welcome := WelcomeMessage{
		Type:        "welcome",
		PlayerID:    playerID,
		WorldWidth:  WorldWidth,
		WorldHeight: WorldHeight,
	}
	if b, err := json.Marshal(welcome); err == nil {
		select {
		case client.Send <- b:
		default:
		}
	}

	go client.writePump()
	client.readPump(engine)
}

func (c *Client) writePump() {
	ticker := time.NewTicker(25 * time.Second)
	defer func() {
		ticker.Stop()
		_ = c.Conn.Close()
	}()

	for {
		select {
		case msg, ok := <-c.Send:
			_ = c.Conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if !ok {
				_ = c.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.Conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.Conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := c.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func (c *Client) readPump(engine *Engine) {
	defer func() {
		engine.LeaveHuman(c.PlayerID)
		c.Close()
	}()

	c.Conn.SetReadLimit(2048)
	_ = c.Conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	c.Conn.SetPongHandler(func(string) error {
		_ = c.Conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})

	for {
		_, data, err := c.Conn.ReadMessage()
		if err != nil {
			break
		}
		var msg ClientInputMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			continue
		}
		if msg.Type == "input" {
			engine.SetPlayerInput(c.PlayerID, msg)
		}
	}
}
