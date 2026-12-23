package ws

import (
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	writeWait                 = 10 * time.Second
	pongWait                  = 60 * time.Second
	pingPeriod                = (pongWait * 9) / 10
	sendBufferSize            = 64
	maxMessageSize            = 1024 // client messages are small JSON
	maxSubscriptionsPerClient = 50
)

// Client wraps a single WebSocket connection.
type Client struct {
	hub    *Hub
	conn   *websocket.Conn
	send   chan []byte
	UserID string

	mu            sync.RWMutex
	subscriptions map[string]bool
}

func NewClient(hub *Hub, conn *websocket.Conn, userID string) *Client {
	return &Client{
		hub:           hub,
		conn:          conn,
		send:          make(chan []byte, sendBufferSize),
		UserID:        userID,
		subscriptions: make(map[string]bool),
	}
}

// ReadPump reads messages from the WebSocket connection.
func (c *Client) ReadPump() {
	defer func() {
		c.hub.unregister <- c
		c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, message, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				slog.Warn("ws read error", "err", err)
			}
			return
		}

		var msg ClientMessage
		if err := json.Unmarshal(message, &msg); err != nil {
			slog.Warn("ws invalid message", "err", err)
			continue
		}

		switch msg.Type {
		case "subscribe":
			c.mu.Lock()
			for _, sym := range msg.Symbols {
				s := strings.ToUpper(strings.TrimSpace(sym))
				if s != "" {
					if len(c.subscriptions) >= maxSubscriptionsPerClient && !c.subscriptions[s] {
						slog.Warn("ws subscription limit reached", "user", c.UserID, "limit", maxSubscriptionsPerClient)
						break
					}
					c.subscriptions[s] = true
					slog.Info("ws subscribe", "symbol", s, "user", c.UserID)
				}
			}
			c.mu.Unlock()
		case "unsubscribe":
			c.mu.Lock()
			for _, sym := range msg.Symbols {
				s := strings.ToUpper(strings.TrimSpace(sym))
				delete(c.subscriptions, s)
				slog.Info("ws unsubscribe", "symbol", s)
			}
			c.mu.Unlock()
		}
	}
}

// WritePump writes messages to the WebSocket connection.
func (c *Client) WritePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case message, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, message); err != nil {
				return
			}
		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// Send enqueues a message. Non-blocking: drops if buffer is full.
func (c *Client) Send(data []byte) {
	select {
	case c.send <- data:
	default:
		slog.Warn("ws send buffer full, dropping message")
	}
}

// GetSubscriptions returns a copy of the client's subscribed symbols.
func (c *Client) GetSubscriptions() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	symbols := make([]string, 0, len(c.subscriptions))
	for s := range c.subscriptions {
		symbols = append(symbols, s)
	}
	return symbols
}

// IsSubscribed checks if the client is subscribed to a symbol.
func (c *Client) IsSubscribed(symbol string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.subscriptions[symbol]
}
