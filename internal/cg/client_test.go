package cg

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The live path cannot be exercised without the hackathon key, so parsing is
// pinned against captured response shapes. Field names here must match what
// api.coingecko.com actually returns; if Coingecko renames one, this fails.
func TestMarketsParsesAndSendsKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/coins/markets" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("x-cg-pro-api-key"); got != "test-key" {
			t.Errorf("analyst plan must send x-cg-pro-api-key, got %q", got)
		}
		if got := r.URL.Query().Get("per_page"); got != "2" {
			t.Errorf("per_page = %s", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"id":"bitcoin","symbol":"btc","name":"Bitcoin","current_price":46554,
			 "market_cap":936934514209,"market_cap_rank":1,"total_volume":28079500309,
			 "price_change_percentage_24h":-3.66175,"circulating_supply":19500000,
			 "ath_change_percentage":-30.1,"last_updated":"2026-12-11T10:00:00Z"}]`))
	}))
	defer srv.Close()

	c := New(PlanAnalyst, "test-key")
	c.BaseURL = srv.URL
	c.HTTP = srv.Client()

	coins, err := c.Markets(context.Background(), "usd", 1, 2, "24h")
	if err != nil {
		t.Fatal(err)
	}
	if len(coins) != 1 {
		t.Fatalf("want 1 coin, got %d", len(coins))
	}
	got := coins[0]
	if got.ID != "bitcoin" || got.Symbol != "btc" || got.MarketCap != 936934514209 {
		t.Fatalf("unexpected coin: %+v", got)
	}
	if got.PriceChange24h != -3.66175 || got.TotalVolume != 28079500309 {
		t.Fatalf("volume/change not parsed: %+v", got)
	}
}

func TestMarketChartZipsPricesAndVolumes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// volumes list is deliberately one shorter: the client must truncate.
		_, _ = w.Write([]byte(`{"prices":[[1,0.1],[2,0.2],[3,0.3]],
			"total_volumes":[[1,100],[2,200]]}`))
	}))
	defer srv.Close()

	c := New(PlanDemo, "k")
	c.BaseURL = srv.URL
	c.HTTP = srv.Client()

	pts, err := c.MarketChart(context.Background(), "x", "usd", 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(pts) != 2 {
		t.Fatalf("want 2 points, got %d", len(pts))
	}
	if pts[1].Price != 0.2 || pts[1].Vol != 200 {
		t.Fatalf("zip wrong: %+v", pts[1])
	}
}

func TestSolanaMint(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"has solana", `{"id":"bonk","platforms":{"solana":"DezXAZ8z7PnrnRJjz3wXBoRgixCa6xjnB7YaB1pPB263","ethereum":""}}`,
			"DezXAZ8z7PnrnRJjz3wXBoRgixCa6xjnB7YaB1pPB263"},
		{"no solana", `{"id":"x","platforms":{"ethereum":"0xabc"}}`, ""},
		{"no platforms", `{"id":"y"}`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := tc.body
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("market_data") != "false" {
					t.Errorf("should ask for a light payload, query = %s", r.URL.RawQuery)
				}
				_, _ = w.Write([]byte(body))
			}))
			defer srv.Close()

			c := New(PlanDemo, "k")
			c.BaseURL = srv.URL
			c.HTTP = srv.Client()

			mint, err := c.SolanaMint(context.Background(), "id")
			if err != nil {
				t.Fatal(err)
			}
			if mint != tc.want {
				t.Fatalf("mint = %q, want %q", mint, tc.want)
			}
		})
	}
}

func TestUpstreamErrorSurfaces(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"status":{"error_code":10002,"error_message":"API Key Missing"}}`))
	}))
	defer srv.Close()

	c := New(PlanDemo, "")
	c.BaseURL = srv.URL
	c.HTTP = srv.Client()

	_, err := c.Markets(context.Background(), "usd", 1, 1, "24h")
	if err == nil {
		t.Fatal("expected error on 401")
	}
	if !strings.Contains(err.Error(), "API Key Missing") {
		t.Fatalf("error should carry upstream message, got %v", err)
	}
}
