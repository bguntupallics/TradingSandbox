package handler

import (
	"log/slog"
	"net/http"

	"github.com/gorilla/websocket"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/auth"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/ws"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // CORS is handled by middleware
	},
}

type WSHandler struct {
	hub    *ws.Hub
	jwtMgr *auth.JWTManager
}

func NewWSHandler(hub *ws.Hub, jwtMgr *auth.JWTManager) *WSHandler {
	return &WSHandler{hub: hub, jwtMgr: jwtMgr}
}

// HandleConnect upgrades the HTTP connection to WebSocket with inline JWT auth.
// Cannot use JWTAuth middleware because logging middleware's responseWriter
// must implement http.Hijacker for the upgrade to work.
func (h *WSHandler) HandleConnect(w http.ResponseWriter, r *http.Request) {
	// Inline JWT auth: cookie first, then ?token= query param
	token := ""
	if cookie, err := r.Cookie(auth.JWTCookieName); err == nil {
		token = cookie.Value
	}
	if token == "" {
		token = r.URL.Query().Get("token")
	}

	if token == "" {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}

	claims, err := h.jwtMgr.ValidateToken(token)
	if err != nil {
		slog.Warn("ws auth failed", "err", err)
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}

	username := claims.Username

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Error("ws upgrade failed", "err", err)
		return
	}

	client := ws.NewClient(h.hub, conn, username)
	if !h.hub.TryRegister(client) {
		conn.WriteMessage(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "too many connections"))
		conn.Close()
		return
	}

	go client.WritePump()
	go client.ReadPump()
}
