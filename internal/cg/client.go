// Package cg is a thin, dependency-free client for the Coingecko REST API.
// It supports both the demo endpoint and the Analyst/Pro keys issued for the
// Long Tail hackathon (header names differ per plan).
package cg

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Plan describes which Coingecko host and auth header to use.
type Plan string

const (
	PlanDemo    Plan = "demo"    // api.coingecko.com + x-cg-demo-api-key
	PlanPro     Plan = "pro"     // pro-api.coingecko.com + x-cg-pro-api-key
	PlanAnalyst Plan = "analyst" // pro host, Analyst plan key
)

// Coin is the subset of /coins/markets we rely on.
type Coin struct {
	ID                string  `json:"id"`
	Symbol            string  `json:"symbol"`
	Name              string  `json:"name"`
	CurrentPrice      float64 `json:"current_price"`
	MarketCap         float64 `json:"market_cap"`
	MarketCapRank     int     `json:"market_cap_rank"`
	TotalVolume       float64 `json:"total_volume"`
	PriceChange24h    float64 `json:"price_change_percentage_24h"`
	CirculatingSupply float64 `json:"circulating_supply"`
	AthChangePct      float64 `json:"ath_change_percentage"`
	LastUpdated       string  `json:"last_updated"`
}

// ChartPoint is one sample of a market chart series.
type ChartPoint struct {
	TS    time.Time
	Price float64
	Vol   float64
}

// Client talks to Coingecko.
type Client struct {
	BaseURL string
	APIKey  string
	Plan    Plan
	HTTP    *http.Client
}

// New builds a client for the given plan. An empty key still works against the
// public demo endpoint, which is rate limited but enough for a smoke test.
func New(plan Plan, apiKey string) *Client {
	host := "https://api.coingecko.com/api/v3"
	if plan == PlanPro || plan == PlanAnalyst {
		host = "https://pro-api.coingecko.com/api/v3"
	}
	return &Client{
		BaseURL: strings.TrimRight(host, "/"),
		APIKey:  apiKey,
		Plan:    plan,
		HTTP:    &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *Client) header(req *http.Request) {
	if c.APIKey == "" {
		return
	}
	if c.Plan == PlanDemo {
		req.Header.Set("x-cg-demo-api-key", c.APIKey)
		return
	}
	req.Header.Set("x-cg-pro-api-key", c.APIKey)
}

func (c *Client) get(ctx context.Context, path string, q url.Values, out any) error {
	u := c.BaseURL + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	c.header(req)
	req.Header.Set("Accept", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("coingecko %s: %w", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("coingecko %s: status %d: %s", path, resp.StatusCode, truncate(string(body), 300))
	}
	return json.Unmarshal(body, out)
}

// Markets returns a page of coins ordered by market cap.
func (c *Client) Markets(ctx context.Context, vs string, page, perPage int, priceChange string) ([]Coin, error) {
	q := url.Values{}
	q.Set("vs_currency", vs)
	q.Set("order", "market_cap_desc")
	q.Set("page", strconv.Itoa(page))
	q.Set("per_page", strconv.Itoa(perPage))
	q.Set("price_change_percentage", priceChange)
	var out []Coin
	err := c.get(ctx, "/coins/markets", q, &out)
	return out, err
}

type rawChart struct {
	Prices       [][2]float64 `json:"prices"`
	TotalVolumes [][2]float64 `json:"total_volumes"`
}

// MarketChart returns price and volume series for the last n days.
func (c *Client) MarketChart(ctx context.Context, id, vs string, days int) ([]ChartPoint, error) {
	q := url.Values{}
	q.Set("vs_currency", vs)
	q.Set("days", strconv.Itoa(days))
	var raw rawChart
	if err := c.get(ctx, "/coins/"+url.PathEscape(id)+"/market_chart", q, &raw); err != nil {
		return nil, err
	}
	n := len(raw.Prices)
	if len(raw.TotalVolumes) < n {
		n = len(raw.TotalVolumes)
	}
	pts := make([]ChartPoint, 0, n)
	for i := 0; i < n; i++ {
		pts = append(pts, ChartPoint{
			TS:    time.UnixMilli(int64(raw.Prices[i][0])).UTC(),
			Price: raw.Prices[i][1],
			Vol:   raw.TotalVolumes[i][1],
		})
	}
	return pts, nil
}

// TokenInfo is the slice of /coins/{id} we need to bridge a Coingecko coin to
// the Solana contract the trade panel has to quote.
type TokenInfo struct {
	ID        string            `json:"id"`
	Platforms map[string]string `json:"platforms"`
}

// SolanaMint returns the coin's SPL token mint, or "" when the coin is not on
// Solana. This is what turns a ranked signal into a tradeable asset, and it
// comes from the same Coingecko data as the scores.
func (c *Client) SolanaMint(ctx context.Context, id string) (string, error) {
	q := url.Values{}
	for _, k := range []string{"localization", "tickers", "market_data", "community_data", "developer_data", "sparkline"} {
		q.Set(k, "false")
	}
	var out TokenInfo
	if err := c.get(ctx, "/coins/"+url.PathEscape(id), q, &out); err != nil {
		return "", err
	}
	return strings.TrimSpace(out.Platforms["solana"]), nil
}

// SourceURL is the human-checkable page behind a coin's numbers. The agent memo
// links every figure to one of these so a judge can verify it by hand.
func SourceURL(id string) string {
	return "https://www.coingecko.com/en/coins/" + id
}

// APIURL exposes the exact endpoint used, for the "traceable" panel in the UI.
func (c *Client) APIURL(path string, q url.Values) string {
	u := c.BaseURL + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	return u
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
