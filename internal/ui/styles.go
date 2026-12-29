package ui

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

var (
	colorPrimary   = lipgloss.Color("#38BDF8") // Sky cyan
	colorSecondary = lipgloss.Color("#818CF8") // Indigo
	colorGreen     = lipgloss.Color("#34D399") // Emerald
	colorAmber     = lipgloss.Color("#FBBF24") // Amber
	colorRed       = lipgloss.Color("#F87171") // Rose
	colorMuted     = lipgloss.Color("#64748B") // Slate
	colorText      = lipgloss.Color("#E2E8F0") // Light slate
	colorBorder    = lipgloss.Color("#334155") // Card border
	colorSelectBg  = lipgloss.Color("#1E293B") // Selected row bg
	colorBadgeBg   = lipgloss.Color("#0F172A")

	titleBadgeStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#0F172A")).
			Background(colorPrimary).
			Padding(0, 1)

	pausedBadgeStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("#0F172A")).
				Background(colorAmber).
				Padding(0, 1)

	cardStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1)

	cardTitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorPrimary)

	mutedStyle = lipgloss.NewStyle().Foreground(colorMuted)
	textStyle  = lipgloss.NewStyle().Foreground(colorText)

	tabActiveStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#0F172A")).
			Background(colorPrimary).
			Padding(0, 2)

	tabInactiveStyle = lipgloss.NewStyle().
				Foreground(colorMuted).
				Background(colorBadgeBg).
				Padding(0, 2)

	tableHeaderStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(colorSecondary).
				BorderStyle(lipgloss.NormalBorder()).
				BorderBottom(true).
				BorderForeground(colorBorder)

	selectedRowStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("#FFFFFF")).
				Background(colorSelectBg)

	modalStyle = lipgloss.NewStyle().
			Border(lipgloss.DoubleBorder()).
			BorderForeground(colorPrimary).
			Background(lipgloss.Color("#0F172A")).
			Padding(1, 2)

	dangerModalStyle = lipgloss.NewStyle().
				Border(lipgloss.DoubleBorder()).
				BorderForeground(colorRed).
				Background(lipgloss.Color("#0F172A")).
				Padding(1, 2)

	footerKeyStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorPrimary)
)

func ThresholdColor(pct float64) color.Color {
	switch {
	case pct >= 80:
		return colorRed
	case pct >= 50:
		return colorAmber
	default:
		return colorGreen
	}
}

// RenderBar renders a color-coded progress bar of width characters.
func RenderBar(pct float64, width int) string {
	if width < 4 {
		width = 4
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	filled := int((pct / 100.0) * float64(width))
	if filled > width {
		filled = width
	}
	empty := width - filled

	fillStyle := lipgloss.NewStyle().Foreground(ThresholdColor(pct))
	emptyStyle := lipgloss.NewStyle().Foreground(colorBorder)

	return fillStyle.Render(strings.Repeat("█", filled)) + emptyStyle.Render(strings.Repeat("░", empty))
}

// RenderSparkline renders a rolling history (0-100%) using Unicode block elements.
func RenderSparkline(history []float64, width int) string {
	blocks := []rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}
	if width <= 0 {
		return ""
	}
	start := 0
	if len(history) > width {
		start = len(history) - width
	}
	slice := history[start:]

	var sb strings.Builder
	if len(slice) < width {
		sb.WriteString(mutedStyle.Render(strings.Repeat("▁", width-len(slice))))
	}
	for _, v := range slice {
		if v < 0 {
			v = 0
		}
		if v > 100 {
			v = 100
		}
		idx := int((v / 100.0) * float64(len(blocks)-1))
		st := lipgloss.NewStyle().Foreground(ThresholdColor(v))
		sb.WriteString(st.Render(string(blocks[idx])))
	}
	return sb.String()
}

func FormatKB(kb uint64) string {
	const (
		mb = 1024.0
		gb = 1024.0 * 1024.0
	)
	f := float64(kb)
	switch {
	case f >= gb:
		return fmt.Sprintf("%.1fG", f/gb)
	case f >= mb:
		return fmt.Sprintf("%.1fM", f/mb)
	default:
		return fmt.Sprintf("%dK", kb)
	}
}

func FormatRate(bps float64) string {
	const (
		kb = 1024.0
		mb = 1024.0 * 1024.0
		gb = 1024.0 * 1024.0 * 1024.0
	)
	switch {
	case bps >= gb:
		return fmt.Sprintf("%.1f GB/s", bps/gb)
	case bps >= mb:
		return fmt.Sprintf("%.1f MB/s", bps/mb)
	case bps >= kb:
		return fmt.Sprintf("%.1f KB/s", bps/kb)
	default:
		return fmt.Sprintf("%.0f B/s", bps)
	}
}

func FormatDuration(d time.Duration) string {
	totalSec := int(d.Seconds())
	days := totalSec / 86400
	hours := (totalSec % 86400) / 3600
	mins := (totalSec % 3600) / 60
	if days > 0 {
		return fmt.Sprintf("%dd %dh %dm", days, hours, mins)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, mins)
	}
	return fmt.Sprintf("%dm %ds", mins, totalSec%60)
}

func Truncate(s string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	if max <= 1 {
		return string(runes[:max])
	}
	return string(runes[:max-1]) + "…"
}

func StateBadge(state string) string {
	switch state {
	case "LISTEN":
		return lipgloss.NewStyle().Foreground(colorGreen).Bold(true).Render(state)
	case "ESTABLISHED":
		return lipgloss.NewStyle().Foreground(colorPrimary).Bold(true).Render(state)
	case "TIME_WAIT", "CLOSE_WAIT", "FIN_WAIT1", "FIN_WAIT2":
		return lipgloss.NewStyle().Foreground(colorAmber).Render(state)
	case "R":
		return lipgloss.NewStyle().Foreground(colorGreen).Bold(true).Render("R")
	case "Z":
		return lipgloss.NewStyle().Foreground(colorRed).Bold(true).Render("Z")
	default:
		return mutedStyle.Render(state)
	}
}
