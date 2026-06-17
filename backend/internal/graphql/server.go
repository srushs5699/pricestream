package graphql

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type gqlRequest struct {
	Query     string                 `json:"query"`
	Variables map[string]interface{} `json:"variables"`
	OpName    string                 `json:"operationName"`
}

type gqlResponse struct {
	Data   interface{} `json:"data,omitempty"`
	Errors []gqlError  `json:"errors,omitempty"`
}

type gqlError struct {
	Message string `json:"message"`
}

// Handler returns a single http.Handler covering /graphql (HTTP) and /ws (WebSocket)
func (r *Resolver) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/graphql", r.httpHandler)
	mux.HandleFunc("/ws", r.wsHandler)
	return mux
}

func (r *Resolver) httpHandler(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	var gqlReq gqlRequest
	if req.Method == http.MethodGet {
		gqlReq.Query = req.URL.Query().Get("query")
	} else {
		if err := json.NewDecoder(req.Body).Decode(&gqlReq); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
	}

	data, errs := r.execute(req.Context(), gqlReq.Query, gqlReq.Variables)
	resp := gqlResponse{Data: data}
	for _, e := range errs {
		resp.Errors = append(resp.Errors, gqlError{Message: e.Error()})
	}
	json.NewEncoder(w).Encode(resp)
}

// execute dispatches a parsed GraphQL query/mutation/subscription
func (r *Resolver) execute(ctx context.Context, query string, vars map[string]interface{}) (interface{}, []error) {
	q := strings.TrimSpace(query)

	// --- Products ---
	if matchOp(q, "query", "products") {
		data, err := r.QueryProducts(ctx)
		return map[string]interface{}{"products": data}, errs(err)
	}

	// --- Product ---
	if matchOp(q, "query", "product") {
		id := strVar(vars, "id")
		data, err := r.QueryProduct(ctx, id)
		return map[string]interface{}{"product": data}, errs(err)
	}

	// --- Price history ---
	if matchOp(q, "query", "priceHistory") {
		pid := strVar(vars, "productId")
		data, err := r.QueryPriceHistory(ctx, pid)
		return map[string]interface{}{"priceHistory": data}, errs(err)
	}

	// --- Signals ---
	if matchOp(q, "query", "signals") {
		var lim *int
		if v, ok := vars["limit"]; ok {
			if n, ok := v.(float64); ok {
				i := int(n)
				lim = &i
			}
		}
		data, err := r.QuerySignals(ctx, lim)
		return map[string]interface{}{"signals": data}, errs(err)
	}

	// --- Watchlist ---
	if matchOp(q, "query", "watchlist") {
		uid := strVar(vars, "userId")
		data, err := r.QueryWatchlist(ctx, uid)
		return map[string]interface{}{"watchlist": data}, errs(err)
	}

	// --- addToWatchlist ---
	if matchOp(q, "mutation", "addToWatchlist") {
		uid := strVar(vars, "userId")
		pid := strVar(vars, "productId")
		thresh := floatVar(vars, "threshold")
		data, err := r.MutationAddToWatchlist(ctx, uid, pid, thresh)
		return map[string]interface{}{"addToWatchlist": data}, errs(err)
	}

	// --- removeFromWatchlist ---
	if matchOp(q, "mutation", "removeFromWatchlist") {
		uid := strVar(vars, "userId")
		pid := strVar(vars, "productId")
		data, err := r.MutationRemoveFromWatchlist(ctx, uid, pid)
		return map[string]interface{}{"removeFromWatchlist": data}, errs(err)
	}

	return nil, []error{fmt.Errorf("unknown query: %s", q[:min(len(q), 60)])}
}

// ---- WebSocket subscription handler ----

type wsMsg struct {
	ID      string          `json:"id"`
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

func (r *Resolver) wsHandler(w http.ResponseWriter, req *http.Request) {
	conn, err := upgrader.Upgrade(w, req, nil)
	if err != nil {
		fmt.Printf("[ws] upgrade error: %v\n", err)
		return
	}
	defer conn.Close()

	ctx, cancel := context.WithCancel(req.Context())
	defer cancel()

	var mu sync.Mutex
	send := func(msg interface{}) {
		mu.Lock()
		defer mu.Unlock()
		conn.WriteJSON(msg)
	}

	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return
		}

		var msg wsMsg
		if err := json.Unmarshal(raw, &msg); err != nil {
			continue
		}

		switch msg.Type {
		case "connection_init":
			send(map[string]string{"type": "connection_ack"})

		case "subscribe", "start":
			var payload gqlRequest
			json.Unmarshal(msg.Payload, &payload)

			q := strings.TrimSpace(payload.Query)

			if matchOp(q, "subscription", "priceUpdated") {
				ch, err := r.SubscribePriceUpdated(ctx)
				if err != nil {
					send(map[string]interface{}{"id": msg.ID, "type": "error", "payload": err.Error()})
					continue
				}
				go func() {
					for p := range ch {
						send(map[string]interface{}{
							"id":   msg.ID,
							"type": "next",
							"payload": map[string]interface{}{
								"data": map[string]interface{}{"priceUpdated": p},
							},
						})
					}
				}()
			}

			if matchOp(q, "subscription", "signalFired") {
				ch, err := r.SubscribeSignalFired(ctx)
				if err != nil {
					send(map[string]interface{}{"id": msg.ID, "type": "error", "payload": err.Error()})
					continue
				}
				go func() {
					for s := range ch {
						send(map[string]interface{}{
							"id":   msg.ID,
							"type": "next",
							"payload": map[string]interface{}{
								"data": map[string]interface{}{"signalFired": s},
							},
						})
					}
				}()
			}

		case "stop", "complete":
			cancel()
			return

		case "connection_terminate":
			return
		}
	}
}

// ---- Helpers ----

func matchOp(q, opType, name string) bool {
	q = strings.ToLower(q)
	name = strings.ToLower(name)
	opType = strings.ToLower(opType)
	return strings.Contains(q, opType) && strings.Contains(q, name)
}

func strVar(vars map[string]interface{}, key string) string {
	if v, ok := vars[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func floatVar(vars map[string]interface{}, key string) float64 {
	if v, ok := vars[key]; ok {
		if f, ok := v.(float64); ok {
			return f
		}
	}
	return 0
}

func errs(err error) []error {
	if err == nil {
		return nil
	}
	return []error{err}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
