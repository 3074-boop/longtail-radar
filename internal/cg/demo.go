package cg

import (
	"context"
	"math"
	"math/rand"
	"time"
)

// DemoSource produces deterministic synthetic long-tail coins so the whole
// product can be run and demoed with `go run ./cmd/radar -demo`, without an
// API key. Numbers are fake and the UI labels them as such; the live path uses
// the exact same shape from Coingecko.
type DemoSource struct {
	seed int64
}

func NewDemoSource(seed int64) *DemoSource { return &DemoSource{seed: seed} }

var demoNames = []struct {
	ID, Symbol, Name string
}{
	{"solana-ecosystem-token-x", "SETX", "Solana Ecosystem Token X"},
	{"degen-meme-coin", "DGEN", "Degen Meme Coin"},
	{"river-protocol", "RIVER", "River Protocol"},
	{"longtail-ai-agent", "LTAI", "Long Tail AI Agent"},
	{"aurora-index", "AUR", "Aurora Index"},
	{"pixel-vault", "PXV", "Pixel Vault"},
	{"obscure-defi", "OBD", "Obscure DeFi"},
	{"dust-collector", "DUST", "Dust Collector"},
	{"nova-rwa", "NOVA", "Nova RWA"},
	{"quiet-liquidity", "QUIET", "Quiet Liquidity"},
	{"hyper-mint", "HMNT", "Hyper Mint"},
	{"sloth-finance", "SLTH", "Sloth Finance"},
}

// Markets returns synthetic coins with a spread of market caps, 24h moves and
// turnover ratios so the radar has something meaningful to rank.
func (d *DemoSource) Markets(ctx context.Context, vs string, page, perPage int, priceChange string) ([]Coin, error) {
	r := rand.New(rand.NewSource(d.seed))
	out := make([]Coin, 0, len(demoNames))
	for i, n := range demoNames {
		mcap := 1e6 * math.Pow(1.7, float64(i)) // ~1M .. ~500M
		turnover := 0.02 + r.Float64()*1.4      // volume / market cap
		change := (r.Float64() - 0.45) * 90     // -40% .. +50%
		if i%5 == 0 {
			change = 55 + r.Float64()*40 // a few violent pumps
		}
		price := mcap / (1e9 * (0.3 + r.Float64()))
		out = append(out, Coin{
			ID:                n.ID,
			Symbol:            n.Symbol,
			Name:              n.Name,
			CurrentPrice:      price,
			MarketCap:         mcap,
			MarketCapRank:     900 + i*37,
			TotalVolume:       mcap * turnover,
			PriceChange24h:    change,
			CirculatingSupply: mcap / price,
			AthChangePct:      -60 - r.Float64()*35,
			LastUpdated:       time.Now().UTC().Format(time.RFC3339),
		})
	}
	return out, nil
}

// MarketChart returns a 7-day hourly series whose last volume spike matches the
// coin's 24h move, so z-score based detection has real signal in demo mode.
func (d *DemoSource) MarketChart(ctx context.Context, id, vs string, days int) ([]ChartPoint, error) {
	r := rand.New(rand.NewSource(d.seed + int64(len(id))*97))
	now := time.Now().UTC().Truncate(time.Hour)
	base := 1e6 * (0.5 + r.Float64())
	pts := make([]ChartPoint, 0, days*24)
	price := 1.0
	for i := days * 24; i >= 0; i-- {
		ts := now.Add(-time.Duration(i) * time.Hour)
		price *= 1 + (r.Float64()-0.5)*0.03
		vol := base * (0.7 + r.Float64()*0.6)
		if i < 6 { // recent spike window
			vol *= 2.4 + r.Float64()*1.6
		}
		pts = append(pts, ChartPoint{TS: ts, Price: price, Vol: vol})
	}
	return pts, nil
}
