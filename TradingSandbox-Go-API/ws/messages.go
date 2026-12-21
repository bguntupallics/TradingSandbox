package ws

// PriceUpdate is sent from server to client when a price changes.
type PriceUpdate struct {
	Type      string  `json:"type"`
	Symbol    string  `json:"symbol"`
	Price     float64 `json:"price"`
	Timestamp string  `json:"timestamp"`
}

// ClientMessage is sent from client to server.
type ClientMessage struct {
	Type    string   `json:"type"`
	Symbols []string `json:"symbols"`
}
