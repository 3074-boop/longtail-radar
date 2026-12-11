package scan

import (
	"testing"
	"time"

	"github.com/kellyh/longtail-radar/internal/cg"
)

func chartFrom(vols []float64) []cg.ChartPoint {
	pts := make([]cg.ChartPoint, len(vols))
	for i, v := range vols {
		pts[i] = cg.ChartPoint{TS: time.Now().Add(-time.Duration(len(vols)-i) * time.Hour), Price: 1, Vol: v}
	}
	return pts
}

func TestZScoreDetectsSpike(t *testing.T) {
	// Slightly noisy week, then one sample 3x the norm -> clearly anomalous.
	z := ZScore([]float64{100, 105, 98, 102, 101, 99, 300})
	if z < 2.5 {
		t.Fatalf("expected spike z-score >= 2.5, got %.2f", z)
	}
	if z := ZScore([]float64{100, 100}); z != 0 {
		t.Fatalf("short series must return 0, got %.2f", z)
	}
	// Flat history followed by a jump still has to be flagged.
	if z := ZScore([]float64{100, 100, 100, 100, 300}); z < 2.5 {
		t.Fatalf("flat-then-jump must be flagged, got %.2f", z)
	}
	if z := ZScore([]float64{100, 100, 100, 100, 100}); z != 0 {
		t.Fatalf("no change must score 0, got %.2f", z)
	}
}

func TestScoreRanksSpikeAboveQuietCoin(t *testing.T) {
	coins := []cg.Coin{
		{ID: "quiet", Symbol: "Q", MarketCap: 50e6, TotalVolume: 1e6, PriceChange24h: 1},
		{ID: "spike", Symbol: "S", MarketCap: 20e6, TotalVolume: 9e6, PriceChange24h: 55},
	}
	hist := map[string][]cg.ChartPoint{
		"quiet": chartFrom([]float64{1e6, 1e6, 1e6, 1e6, 1e6, 1e6, 1e6}),
		"spike": chartFrom([]float64{1e6, 1e6, 1e6, 1e6, 1e6, 1e6, 9e6}),
	}
	got := Score(coins, hist, DefaultOptions())
	if len(got) != 2 {
		t.Fatalf("want 2 signals, got %d", len(got))
	}
	if got[0].ID != "spike" {
		t.Fatalf("spike must rank first, got %s", got[0].ID)
	}
	if got[0].Score <= got[1].Score {
		t.Fatalf("expected spike score %.1f > quiet score %.1f", got[0].Score, got[1].Score)
	}
}

func TestThinLiquidityAndDustFilter(t *testing.T) {
	coins := []cg.Coin{
		{ID: "dust", Symbol: "D", MarketCap: 10_000, TotalVolume: 1_000},
		{ID: "thin", Symbol: "T", MarketCap: 1e6, TotalVolume: 100, PriceChange24h: 0},
	}
	got := Score(coins, nil, DefaultOptions())
	if len(got) != 1 || got[0].ID != "thin" {
		t.Fatalf("dust must be filtered out, got %+v", got)
	}
	found := false
	for _, f := range got[0].Flags {
		if f.Code == "thin_liquidity" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected thin_liquidity flag, got %+v", got[0].Flags)
	}
}

func TestScoreIsBounded(t *testing.T) {
	s := Signal{VolumeZScore: 100, Turnover: 50, Change24h: 999}
	if v := scoreOf(s); v > 100 || v < 0 {
		t.Fatalf("score out of range: %.1f", v)
	}
}
