package web

import (
	"fmt"
	"html/template"
	"strings"

	"github.com/pblumer/sackgeld/internal/analytics"
	"github.com/pblumer/sackgeld/internal/money"
)

// Charts are rendered server-side as accessible SVG with a text/table alternative
// in the template. Colours come from CSS custom properties (light/dark mode).

type chartData struct {
	SVG     template.HTML
	Summary string
}

func scale(v, lo, hi money.Amount, h float64) float64 {
	if hi == lo {
		return h / 2
	}
	return h - float64(v-lo)/float64(hi-lo)*h
}

// lineChart draws total wealth and saved money over time.
func lineChart(series []analytics.Point, pg *Page) chartData {
	if len(series) < 2 {
		return chartData{}
	}
	const w, h = 320.0, 140.0
	lo, hi := money.Amount(0), money.Amount(0)
	for _, p := range series {
		hi = max(hi, p.Wealth, p.Saved)
		lo = min(lo, p.Wealth, p.Saved)
	}
	if hi == lo {
		hi = lo + 100
	}
	var wealth, saved strings.Builder
	for i, p := range series {
		x := float64(i) / float64(len(series)-1) * w
		cmd := "L"
		if i == 0 {
			cmd = "M"
		}
		fmt.Fprintf(&wealth, "%s%.1f %.1f", cmd, x, scale(p.Wealth, lo, hi, h))
		fmt.Fprintf(&saved, "%s%.1f %.1f", cmd, x, scale(p.Saved, lo, hi, h))
	}
	first, last := series[0], series[len(series)-1]
	area := wealth.String() + fmt.Sprintf("L%.1f %.1fL0 %.1fZ", w, h, h)
	svg := fmt.Sprintf(`<svg viewBox="0 -6 %.0f %.0f" class="chart-line" role="img" aria-label="%s" preserveAspectRatio="none">`+
		`<path class="chart-area" d="%s"/><path class="chart-wealth" d="%s"/><path class="chart-saved" d="%s"/></svg>`,
		w, h+12, template.HTMLEscapeString(pg.T("insights.chart_balance")), area, wealth.String(), saved.String())
	return chartData{
		SVG: template.HTML(svg), //nolint:gosec // numbers and escaped label only
		Summary: pg.T("insights.chart_balance_summary", "from", pg.D(first.Date), "start", pg.M(first.Wealth),
			"to", pg.D(last.Date), "end", pg.M(last.Wealth), "saved", pg.M(last.Saved)),
	}
}

// barChart draws spending per bucket.
func barChart(points []analytics.Point, pg *Page) chartData {
	if len(points) == 0 {
		return chartData{}
	}
	const w, h = 320.0, 100.0
	hi := money.Amount(1)
	for _, p := range points {
		hi = max(hi, p.Wealth)
	}
	bw := w / float64(len(points))
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %.0f %.0f" class="chart-bars" role="img" aria-label="%s" preserveAspectRatio="none">`, w, h,
		template.HTMLEscapeString(pg.T("insights.chart_spending")))
	for i, p := range points {
		bh := float64(p.Wealth) / float64(hi) * (h - 4)
		if p.Wealth > 0 && bh < 2 {
			bh = 2
		}
		fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="2"><title>%s: %s</title></rect>`,
			float64(i)*bw+bw*0.15, h-bh, bw*0.7, bh, template.HTMLEscapeString(pg.D(p.Date)), template.HTMLEscapeString(pg.M(p.Wealth)))
	}
	b.WriteString(`</svg>`)
	return chartData{SVG: template.HTML(b.String())} //nolint:gosec // escaped
}

// CategoryBar is one row of the expenses-by-category breakdown.
type CategoryBar struct {
	Slice   analytics.Slice
	Percent int
}

func categoryBars(slices []analytics.Slice, total money.Amount) []CategoryBar {
	var out []CategoryBar
	for _, s := range slices {
		pct := 0
		if total > 0 {
			pct = int(int64(s.Amount) * 100 / int64(total))
		}
		out = append(out, CategoryBar{s, min(max(pct, 1), 100)})
	}
	return out
}
