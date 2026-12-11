package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/kellyh/longtail-radar/internal/mh"
)

// MHer is the slice of the MultiHopper client this server needs. Keeping it an
// interface means the binary still builds and serves ranking when no key is set.
type MHer interface {
	Estimate(ctx context.Context, req mh.EstimateRequest) (*mh.Estimate, error)
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// handleMHEstimate answers "what would a multi-hop payout of this token cost?".
// It resolves the ranked coin to its SPL mint first, so the number the UI shows
// comes from the same mint the swap panel would use.
func (s *Server) handleMHEstimate(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, `{"error":"id required"}`, http.StatusBadRequest)
		return
	}
	if s.MultiHopper == nil {
		http.Error(w, `{"error":"multihopper not configured: set MULTIHOPPER_API_KEY (mh_test_ on devnet, mh_live_ on mainnet)"}`, http.StatusServiceUnavailable)
		return
	}
	amount := r.URL.Query().Get("amount")
	if amount == "" {
		http.Error(w, `{"error":"amount required (raw units)"}`, http.StatusBadRequest)
		return
	}
	hops, err := strconv.Atoi(orDefault(r.URL.Query().Get("hops"), "7"))
	if err != nil || hops < 1 || hops > 20 {
		http.Error(w, `{"error":"hops must be 1..20"}`, http.StatusBadRequest)
		return
	}
	decimals, err := strconv.Atoi(orDefault(r.URL.Query().Get("decimals"), "6"))
	if err != nil || decimals < 0 || decimals > 18 {
		http.Error(w, `{"error":"decimals must be 0..18"}`, http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	mint := solMint
	if !s.Demo && s.Minter != nil {
		m, err := s.Minter.SolanaMint(ctx, id)
		if err != nil {
			http.Error(w, `{"error":"mint lookup: `+escape(err.Error())+`"}`, http.StatusBadGateway)
			return
		}
		mint = m
	}

	est, err := s.MultiHopper.Estimate(ctx, mh.EstimateRequest{
		TokenMint:     mint,
		AmountRaw:     amount,
		TokenDecimals: decimals,
		Hops:          hops,
	})
	if err != nil {
		var apiErr *mh.APIError
		status := http.StatusBadGateway
		if errors.As(err, &apiErr) && apiErr.Status == http.StatusUnauthorized {
			status = http.StatusServiceUnavailable
		}
		http.Error(w, `{"error":"`+escape(err.Error())+`"}`, status)
		return
	}
	writeJSON(w, map[string]any{
		"id":       id,
		"mint":     mint,
		"demo":     s.Demo,
		"hops":     hops,
		"decimals": decimals,
		"amount":   amount,
		"estimate": est,
	})
}
