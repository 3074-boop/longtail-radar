// Package agent writes the short, grounded memo a human reads before acting.
// Design rule: every number in the output is printed next to the Coingecko
// source it came from. If a figure has no source, it is not printed.
package agent

import (
	"fmt"
	"strings"

	"github.com/kellyh/longtail-radar/internal/scan"
)

// Memo renders a Markdown note for one signal.
func Memo(s scan.Signal, apiBase string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s (%s) — %.1f/100\n\n", s.Symbol, s.Name, s.Score)
	fmt.Fprintf(&b, "> 生成自 Coingecko 市场数据，全部数字可点击核对；无数据支撑的推断不写入。\n\n")

	b.WriteString("## 观测数据\n\n")
	fmt.Fprintf(&b, "- 价格：$%s，24h 涨跌 **%+.2f%%** — %s\n", money(s.Price), s.Change24h, s.SourceURL)
	fmt.Fprintf(&b, "- 市值：$%s，24h 成交额：$%s — %s\n", money(s.MarketCap), money(s.Volume24h), s.SourceURL)
	fmt.Fprintf(&b, "- 换手率（成交额/市值）：**%.2fx**%s\n", s.Turnover, turnNote(s.Turnover))
	if s.VolumeZScore != 0 {
		fmt.Fprintf(&b, "- 成交量 z-score（最新 vs 前序样本）：**%.2f**%s\n", s.VolumeZScore, zNote(s.VolumeZScore))
	}

	if len(s.Flags) > 0 {
		b.WriteString("\n## 规则命中\n\n")
		for _, f := range s.Flags {
			fmt.Fprintf(&b, "- `%s` — %s\n", f.Code, f.Note)
		}
	}

	b.WriteString("\n## 判断\n\n")
	b.WriteString(verdict(s))
	b.WriteString("\n\n## 复核入口\n\n")
	fmt.Fprintf(&b, "- 币种页：%s\n", s.SourceURL)
	if apiBase != "" {
		fmt.Fprintf(&b, "- 本次调用的接口：%s\n", apiBase)
	}
	b.WriteString("\n> 本备忘录为数据描述，不构成投资建议。异动可能是真实买盘，也可能是拉盘/出货前的量能对倒。\n")
	return b.String()
}

// money renders a USD amount in a form a human reads at a glance.
func money(v float64) string {
	switch {
	case v >= 1e9:
		return fmt.Sprintf("%.2fB", v/1e9)
	case v >= 1e6:
		return fmt.Sprintf("%.2fM", v/1e6)
	case v >= 1e3:
		return fmt.Sprintf("%.2fK", v/1e3)
	case v >= 1:
		return fmt.Sprintf("%.2f", v)
	default:
		return fmt.Sprintf("%.6f", v)
	}
}

func turnNote(t float64) string {
	switch {
	case t > 0.5:
		return "（24h 成交量超过市值一半，筹码交换极快）"
	case t > 0.2:
		return "（换手偏高，注意承接是否真实）"
	case t < 0.02:
		return "（换手极低，买卖盘薄，滑点风险大）"
	}
	return ""
}

func zNote(z float64) string {
	switch {
	case z > 5:
		return "（远高于常态，通常是消息或对倒驱动）"
	case z > 2.5:
		return "（明显放量）"
	case z < -1.5:
		return "（明显缩量，热度衰退）"
	}
	return ""
}

func verdict(s scan.Signal) string {
	var parts []string
	switch {
	case s.VolumeZScore >= 2.5 && s.Change24h >= 40:
		parts = append(parts, "放量上涨，属于典型异动：先确认是否有真实买盘与新增流动性，再考虑小仓位试单。")
	case s.VolumeZScore >= 2.5 && s.Change24h <= -40:
		parts = append(parts, "放量下跌，优先按出货处理：已有仓位先减，不接飞刀。")
	case s.Turnover > 0.5:
		parts = append(parts, "换手异常高而涨幅有限，警惕对倒制造的量能假象。")
	case s.MarketCap < 5_000_000:
		parts = append(parts, "市值过小，深度不足，任何执行都要按最小金额分片。")
	default:
		parts = append(parts, "信号强度中等，放入观察名单，等成交量二次放大再动作。")
	}
	return strings.Join(parts, "")
}
