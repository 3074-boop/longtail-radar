// Package api exposes the radar over HTTP and proxies the Solana swap calls the
// browser needs. It holds no keys: the Coingecko key comes from env, and all
// transaction signing happens in the user's wallet.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/kellyh/longtail-radar/internal/agent"
	"github.com/kellyh/longtail-radar/internal/cg"
	"github.com/kellyh/longtail-radar/internal/scan"
)

// Provider is either the live Coingecko client or the demo source.
type Provider interface {
	Markets(ctx context.Context, vs string, page, perPage int, priceChange string) ([]cg.Coin, error)
	MarketChart(ctx context.Context, id, vs string, days int) ([]cg.ChartPoint, error)
}

// Minter resolves a Coingecko coin id to its Solana SPL mint. It is optional:
// demo mode and keyless runs still serve the ranking, they just cannot trade.
type Minter interface {
	SolanaMint(ctx context.Context, id string) (string, error)
}

type cached struct {
	at      time.Time
	signals []scan.Signal
	sources map[string]string // coin id -> api url used
}

// Server wires the radar together.
type Server struct {
	Provider Provider
	Minter   Minter
	// MultiHopper is optional: when nil the estimate endpoint returns 503 and the
	// rest of the radar behaves exactly as before.
	MultiHopper MHer
	Opt         scan.Options
	Demo        bool
	APIBase     func(id string) string

	mu   sync.RWMutex
	data cached
	ttl  time.Duration
	// jupiter endpoints, overridable for tests
	JupQuote string
	JupSwap  string
}

// New builds a server with sane defaults.
func New(p Provider, demo bool, apiBase func(string) string) *Server {
	return &Server{
		Provider: p,
		Opt:      scan.DefaultOptions(),
		Demo:     demo,
		APIBase:  apiBase,
		ttl:      60 * time.Second,
		JupQuote: "https://lite-api.jup.ag/swap/v1/quote",
		JupSwap:  "https://lite-api.jup.ag/swap/v1/swap",
	}
}

// Routes returns the mux, including static files from web/.
func (s *Server) Routes(webDir string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"ok": true, "demo": s.Demo})
	})
	mux.HandleFunc("GET /api/signals", s.handleSignals)
	mux.HandleFunc("GET /api/memo", s.handleMemo)
	mux.HandleFunc("GET /api/mint", s.handleMint)
	mux.HandleFunc("GET /api/mh/estimate", s.handleMHEstimate)
	mux.HandleFunc("GET /api/quote", s.handleQuote)
	mux.HandleFunc("POST /api/swap", s.handleSwap)
	mux.Handle("/", http.FileServer(http.Dir(webDir)))
	return mux
}

func (s *Server) refresh(ctx context.Context, force bool) (cached, error) {
	s.mu.RLock()
	c := s.data
	s.mu.RUnlock()
	if !force && time.Since(c.at) < s.ttl && len(c.signals) > 0 {
		return c, nil
	}

	coins, err := s.Provider.Markets(ctx, "usd", 1, 120, "24h")
	if err != nil {
		return c, err
	}
	hist := make(map[string][]cg.ChartPoint, len(coins))
	sources := make(map[string]string, len(coins))
	for i, coin := range coins {
		if i >= 40 { // stay well inside free-tier rate limits
			break
		}
		pts, err := s.Provider.MarketChart(ctx, coin.ID, "usd", 7)
		if err != nil {
			log.Printf("chart %s: %v", coin.ID, err)
			continue
		}
		hist[coin.ID] = pts
		if s.APIBase != nil {
			sources[coin.ID] = s.APIBase(coin.ID)
		}
	}
	sig := scan.Score(coins, hist, s.Opt)
	next := cached{at: time.Now(), signals: sig, sources: sources}
	s.mu.Lock()
	s.data = next
	s.mu.Unlock()
	return next, nil
}

func (s *Server) handleSignals(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	force := r.URL.Query().Get("refresh") == "1"
	c, err := s.refresh(ctx, force)
	if err != nil {
		http.Error(w, `{"error":"upstream: `+escape(err.Error())+`"}`, http.StatusBadGateway)
		return
	}
	limit := 20
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 && v <= 100 {
		limit = v
	}
	sig := c.signals
	if len(sig) > limit {
		sig = sig[:limit]
	}
	writeJSON(w, map[string]any{
		"demo":      s.Demo,
		"generated": c.at.UTC().Format(time.RFC3339),
		"count":     len(sig),
		"signals":   sig,
	})
}

func (s *Server) handleMemo(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, `{"error":"id required"}`, http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	c, err := s.refresh(ctx, false)
	if err != nil {
		http.Error(w, `{"error":"upstream: `+escape(err.Error())+`"}`, http.StatusBadGateway)
		return
	}
	for _, sig := range c.signals {
		if sig.ID == id {
			writeJSON(w, map[string]any{
				"id":       id,
				"markdown": agent.Memo(sig, c.sources[id]),
				"signal":   sig,
			})
			return
		}
	}
	http.Error(w, `{"error":"signal not found"}`, http.StatusNotFound)
}

// handleMint maps a ranked coin to its Solana contract address.
func (s *Server) handleMint(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, `{"error":"id required"}`, http.StatusBadRequest)
		return
	}
	if s.Demo {
		// Demo coins are synthetic: SOL stands in so the quote path stays walkable,
		// and the flag keeps the UI from pretending this is a real contract.
		writeJSON(w, map[string]any{
			"id":   id,
			"mint": solMint,
			"demo": true,
			"note": "demo 数据中的币种没有真实合约，此处用 SOL 占位演示报价链路",
		})
		return
	}
	if s.Minter == nil {
		http.Error(w, `{"error":"no coingecko key: mint lookup unavailable"}`, http.StatusServiceUnavailable)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	mint, err := s.Minter.SolanaMint(ctx, id)
	if err != nil {
		http.Error(w, `{"error":"upstream: `+escape(err.Error())+`"}`, http.StatusBadGateway)
		return
	}
	writeJSON(w, map[string]any{
		"id":     id,
		"mint":   mint,
		"demo":   false,
		"source": cg.SourceURL(id),
	})
}

// handleQuote proxies a Jupiter quote so the browser never needs a server key.
func (s *Server) handleQuote(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	for _, k := range []string{"inputMint", "outputMint", "amount"} {
		if q.Get(k) == "" {
			http.Error(w, `{"error":"`+k+` required"}`, http.StatusBadRequest)
			return
		}
	}
	if q.Get("slippageBps") == "" {
		q.Set("slippageBps", "50")
	}
	s.proxyGet(w, r, s.JupQuote+"?"+q.Encode())
}

type swapReq struct {
	QuoteResponse json.RawMessage `json:"quoteResponse"`
	UserPublicKey string          `json:"userPublicKey"`
	WrapAndUnwrap bool            `json:"wrapAndUnwrapSol"`
}

// handleSwap asks Jupiter to build the transaction for the user's wallet to sign.
func (s *Server) handleSwap(w http.ResponseWriter, r *http.Request) {
	var req swapReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, `{"error":"bad json"}`, http.StatusBadRequest)
		return
	}
	if len(req.QuoteResponse) == 0 || req.UserPublicKey == "" {
		http.Error(w, `{"error":"quoteResponse and userPublicKey required"}`, http.StatusBadRequest)
		return
	}
	body, _ := json.Marshal(map[string]any{
		"quoteResponse":           req.QuoteResponse,
		"userPublicKey":           req.UserPublicKey,
		"wrapAndUnwrapSol":        true,
		"dynamicComputeUnitLimit": true,
	})
	resp, err := http.Post(s.JupSwap, "application/json", bytes.NewReader(body))
	if err != nil {
		http.Error(w, `{"error":"jupiter swap: `+escape(err.Error())+`"}`, http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func (s *Server) proxyGet(w http.ResponseWriter, r *http.Request, url string) {
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, url, nil)
	if err != nil {
		http.Error(w, `{"error":"bad request"}`, http.StatusBadRequest)
		return
	}
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		http.Error(w, `{"error":"jupiter: `+escape(err.Error())+`"}`, http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

var errNotFound = errors.New("not found")

// solMint is used only to keep the demo quote path walkable.
const solMint = "So11111111111111111111111111111111111111112"

func escape(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return ""
	}
	return string(b[1 : len(b)-1])
}

// Env reads a variable with a default.
func Env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
