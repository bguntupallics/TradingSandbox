package handler

import (
	"log/slog"
	"net/http"

	"github.com/gorilla/websocket"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/auth"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/middleware"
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
	hub           *ws.Hub
	jwtMgr        *auth.JWTManager
	sessionActive middleware.SessionChecker
}

func NewWSHandler(hub *ws.Hub, jwtMgr *auth.JWTManager, sessionActive middleware.SessionChecker) *WSHandler {
	return &WSHandler{hub: hub, jwtMgr: jwtMgr, sessionActive: sessionActive}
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
	if active, err := h.sessionActive(r.Context(), username, claims.IssuedTime()); err != nil || !active {
		slog.Warn("ws session no longer valid", "user", username, "err", err)
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}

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
