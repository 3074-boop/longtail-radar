// Package scan turns raw market data into ranked "something is moving here"
// signals. It is deliberately deterministic and dependency-free: the same input
// always yields the same ranking, which makes the product auditable.
package scan

import (
	"math"
	"sort"

	"github.com/kellyh/longtail-radar/internal/cg"
)

// Flag is a human-readable risk or opportunity marker attached to a signal.
type Flag struct {
	Code string `json:"code"`
	Note string `json:"note"`
}

// Signal is one ranked long-tail coin observation.
type Signal struct {
	ID           string          `json:"id"`
	Symbol       string          `json:"symbol"`
	Name         string          `json:"name"`
	Price        float64         `json:"price"`
	MarketCap    float64         `json:"market_cap"`
	Volume24h    float64         `json:"volume_24h"`
	Change24h    float64         `json:"change_24h"`
	Turnover     float64         `json:"turnover"` // volume / market cap
	VolumeZScore float64         `json:"volume_zscore"`
	Score        float64         `json:"score"` // 0..100
	Flags        []Flag          `json:"flags"`
	SourceURL    string          `json:"source_url"`
	LastUpdated  string          `json:"last_updated"`
	History      []cg.ChartPoint `json:"-"`
}

// Options tunes detection thresholds.
type Options struct {
	MinMarketCap float64 // ignore dust below this
	VolSpikeZ    float64 // z-score that counts as a volume spike
	PumpPct      float64 // 24h change that counts as a pump
	DumpPct      float64 // 24h change that counts as a dump
	ThinMcap     float64 // market cap under which liquidity is "thin"
}

// DefaultOptions are the thresholds shipped in the README.
func DefaultOptions() Options {
	return Options{
		MinMarketCap: 200_000,
		VolSpikeZ:    2.5,
		PumpPct:      40,
		DumpPct:      -40,
		ThinMcap:     5_000_000,
	}
}

// ZScore returns how many standard deviations the last sample of series sits
// above the mean of the earlier samples. Zero when there is not enough data.
func ZScore(series []float64) float64 {
	if len(series) < 4 {
		return 0
	}
	last := series[len(series)-1]
	prev := series[:len(series)-1]
	var sum float64
	for _, v := range prev {
		sum += v
	}
	mean := sum / float64(len(prev))
	var sq float64
	for _, v := range prev {
		sq += (v - mean) * (v - mean)
	}
	sd := math.Sqrt(sq / float64(len(prev)))
	if sd == 0 {
		// A perfectly flat history has no scale of its own; fall back to a
		// relative unit so a sudden jump is still flagged instead of silently
		// scoring zero.
		if mean == 0 {
			return 0
		}
		return (last - mean) / (mean * 0.05)
	}
	return (last - mean) / sd
}

// Score ranks coins by a weighted blend of volume anomaly, turnover and
// absolute price move. It never invents data: absent history contributes zero.
func Score(coins []cg.Coin, hist map[string][]cg.ChartPoint, opt Options) []Signal {
	out := make([]Signal, 0, len(coins))
	for _, c := range coins {
		if c.MarketCap < opt.MinMarketCap {
			continue
		}
		s := Signal{
			ID:          c.ID,
			Symbol:      c.Symbol,
			Name:        c.Name,
			Price:       c.CurrentPrice,
			MarketCap:   c.MarketCap,
			Volume24h:   c.TotalVolume,
			Change24h:   c.PriceChange24h,
			LastUpdated: c.LastUpdated,
			SourceURL:   cg.SourceURL(c.ID),
		}
		if c.MarketCap > 0 {
			s.Turnover = c.TotalVolume / c.MarketCap
		}
		if pts, ok := hist[c.ID]; ok && len(pts) > 0 {
			vols := make([]float64, 0, len(pts))
			for _, p := range pts {
				vols = append(vols, p.Vol)
			}
			s.VolumeZScore = ZScore(vols)
			s.History = pts
		}

		flags := make([]Flag, 0, 4)
		if s.VolumeZScore >= opt.VolSpikeZ {
			flags = append(flags, Flag{"volume_spike", "24h volume is well above its 7-day norm"})
		}
		if c.PriceChange24h >= opt.PumpPct {
			flags = append(flags, Flag{"pump_24h", "price moved up hard within 24h"})
		}
		if c.PriceChange24h <= opt.DumpPct {
			flags = append(flags, Flag{"dump_24h", "price dropped hard within 24h"})
		}
		if c.MarketCap < opt.ThinMcap {
			flags = append(flags, Flag{"thin_liquidity", "market cap under the thin-liquidity threshold"})
		}
		if s.Turnover > 0.5 {
			flags = append(flags, Flag{"high_turnover", "volume exceeds half of market cap in 24h"})
		}
		s.Flags = flags
		s.Score = scoreOf(s)
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score == out[j].Score {
			return out[i].Volume24h > out[j].Volume24h
		}
		return out[i].Score > out[j].Score
	})
	return out
}

// scoreOf blends the components into 0..100. Weights are documented in README
// so a reader can argue with them.
func scoreOf(s Signal) float64 {
	z := clamp(s.VolumeZScore/5, 0, 1) * 45
	turn := clamp(s.Turnover/1.0, 0, 1) * 25
	move := clamp(math.Abs(s.Change24h)/60, 0, 1) * 30
	v := z + turn + move
	if v > 100 {
		v = 100
	}
	return math.Round(v*10) / 10
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
