package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/tushar-k-ray/sysmon/internal/proc"
)

func (m Model) View() tea.View {
	view := tea.NewView(m.renderContent())
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	return view
}

func (m Model) renderContent() string {
	if m.width == 0 {
		return "Loading sysmon..."
	}

	w := m.width
	if w < 60 {
		w = 60
	}

	header := m.renderHeader(w)
	metrics := m.renderMetricsRow(w)
	tabs := m.renderTabBar(w)
	table := m.renderTableCard(w)
	footer := m.renderFooter(w)

	base := lipgloss.JoinVertical(lipgloss.Left, header, metrics, tabs, table, footer)

	if m.confirmKill {
		return m.renderOverlay(base, m.renderKillModal())
	}
	if m.showDetail {
		rows := m.filteredProcesses()
		if m.cursor >= 0 && m.cursor < len(rows) {
			return m.renderOverlay(base, m.renderDetailModal(rows[m.cursor]))
		}
	}

	return base
}

func (m Model) renderHeader(w int) string {
	left := titleBadgeStyle.Render("SYSMON") + "  " +
		lipgloss.NewStyle().Bold(true).Foreground(colorText).Render(m.stats.Hostname) +
		mutedStyle.Render(fmt.Sprintf("  up %s", FormatDuration(m.stats.Uptime)))

	rightParts := []string{
		mutedStyle.Render(fmt.Sprintf("load %.2f %.2f %.2f", m.stats.Load1, m.stats.Load5, m.stats.Load15)),
		mutedStyle.Render(fmt.Sprintf("%.2fs", m.interval.Seconds())),
	}
	if m.paused {
		rightParts = append(rightParts, pausedBadgeStyle.Render("PAUSED"))
	}
	right := strings.Join(rightParts, "  ")

	// cardStyle.Width(w-2) includes 2 border cols + 2 padding cols in Lip Gloss v2,
	// leaving w-6 columns for inner content.
	gap := w - lipgloss.Width(left) - lipgloss.Width(right) - 6
	if gap < 1 {
		gap = 1
	}

	content := left + strings.Repeat(" ", gap) + right
	return cardStyle.Width(w - 2).Render(content)
}

func (m Model) renderMetricsRow(w int) string {
	leftW := (w - 4) / 2
	rightW := w - 4 - leftW

	cpuCard := m.renderCPUCard(leftW)
	memCard := m.renderMemNetCard(rightW)

	return lipgloss.JoinHorizontal(lipgloss.Top, cpuCard, memCard)
}

func (m Model) renderCPUCard(cardW int) string {
	innerW := cardW - 4
	if innerW < 20 {
		innerW = 20
	}

	title := cardTitleStyle.Render("CPU") + "  " +
		lipgloss.NewStyle().Bold(true).Foreground(ThresholdColor(m.stats.CPUTotal)).
			Render(fmt.Sprintf("%5.1f%%", m.stats.CPUTotal))

	barW := innerW - 2
	aggBar := RenderBar(m.stats.CPUTotal, barW)
	spark := RenderSparkline(m.cpuHistory, barW)

	var coreLines []string
	cores := m.stats.CPUCores
	maxCoresToShow := 8
	if len(cores) > 0 {
		cols := 2
		if innerW < 36 {
			cols = 1
		}
		limit := len(cores)
		if limit > maxCoresToShow {
			limit = maxCoresToShow
		}
		colW := (innerW - (cols - 1)*2) / cols
		miniBarW := colW - 11
		if miniBarW < 4 {
			miniBarW = 4
		}

		for i := 0; i < limit; i += cols {
			var row []string
			for c := 0; c < cols && i+c < limit; c++ {
				idx := i + c
				pct := cores[idx]
				cell := fmt.Sprintf("c%-2d %s %4.0f%%", idx, RenderBar(pct, miniBarW), pct)
				row = append(row, cell)
			}
			coreLines = append(coreLines, strings.Join(row, "  "))
		}
		if len(cores) > maxCoresToShow {
			coreLines = append(coreLines, mutedStyle.Render(fmt.Sprintf("+%d more cores", len(cores)-maxCoresToShow)))
		}
	}

	lines := []string{title, aggBar, spark}
	lines = append(lines, coreLines...)

	return cardStyle.Width(cardW).Height(7).Render(strings.Join(lines, "\n"))
}

func (m Model) renderMemNetCard(cardW int) string {
	innerW := cardW - 4
	if innerW < 20 {
		innerW = 20
	}

	memPct := m.stats.MemPercent()
	memLabel := fmt.Sprintf("RAM   %s / %s (%4.1f%%)",
		FormatKB(m.stats.MemUsedKB), FormatKB(m.stats.MemTotalKB), memPct)
	memBar := RenderBar(memPct, innerW-2)

	swapPct := m.stats.SwapPercent()
	swapLabel := fmt.Sprintf("SWAP  %s / %s (%4.1f%%)",
		FormatKB(m.stats.SwapUsedKB), FormatKB(m.stats.SwapTotalKB), swapPct)
	swapBar := RenderBar(swapPct, innerW-2)

	netLine := fmt.Sprintf("%s %s   %s %s",
		lipgloss.NewStyle().Foreground(colorGreen).Bold(true).Render("↓ RX"),
		textStyle.Render(FormatRate(m.stats.NetRxBps)),
		lipgloss.NewStyle().Foreground(colorPrimary).Bold(true).Render("↑ TX"),
		textStyle.Render(FormatRate(m.stats.NetTxBps)),
	)

	countsLine := mutedStyle.Render(fmt.Sprintf("Procs: %d   Sockets: %d", len(m.processes), len(m.sockets)))

	lines := []string{
		cardTitleStyle.Render("MEMORY & NETWORK"),
		textStyle.Render(memLabel),
		memBar,
		textStyle.Render(swapLabel),
		swapBar,
		netLine,
		countsLine,
	}

	return cardStyle.Width(cardW).Height(7).Render(strings.Join(lines, "\n"))
}

func (m Model) renderTabBar(w int) string {
	procTab := fmt.Sprintf("1 Processes (%d)", len(m.filteredProcesses()))
	sockTab := fmt.Sprintf("2 Sockets (%d)", len(m.filteredSockets()))

	var t1, t2 string
	if m.activeTab == tabProcesses {
		t1 = tabActiveStyle.Render(procTab)
		t2 = tabInactiveStyle.Render(sockTab)
	} else {
		t1 = tabInactiveStyle.Render(procTab)
		t2 = tabActiveStyle.Render(sockTab)
	}

	sortLabel := ""
	if m.activeTab == tabProcesses {
		dir := "↓"
		if !m.sortDesc {
			dir = "↑"
		}
		names := map[SortKey]string{
			SortCPU:  "CPU",
			SortMem:  "MEM",
			SortPID:  "PID",
			SortName: "NAME",
		}
		sortLabel = mutedStyle.Render(fmt.Sprintf("  sort: %s %s", names[m.sortKey], dir))
	}

	filterBox := ""
	if m.filtering {
		filterBox = "  " + lipgloss.NewStyle().Foreground(colorPrimary).Render("/") + m.filter.View()
	} else if m.filter.Value() != "" {
		filterBox = "  " + mutedStyle.Render("filter: ") +
			lipgloss.NewStyle().Foreground(colorAmber).Render(m.filter.Value())
	}

	return " " + t1 + " " + t2 + sortLabel + filterBox
}

func (m Model) renderTableCard(w int) string {
	// cardStyle.Width(w-2) includes 2 border cols + 2 padding cols in Lip Gloss v2.
	innerW := w - 6
	if innerW < 40 {
		innerW = 40
	}
	visRows := m.tableVisibleRows()

	var lines []string
	if m.activeTab == tabProcesses {
		lines = m.renderProcessRows(innerW, visRows)
	} else {
		lines = m.renderSocketRows(innerW, visRows)
	}

	return cardStyle.Width(w - 2).Render(strings.Join(lines, "\n"))
}

func (m Model) renderProcessRows(w, visRows int) []string {
	rows := m.filteredProcesses()
	cmdW := w - 48
	if cmdW < 12 {
		cmdW = 12
	}

	hdr := fmt.Sprintf("%-7s %-10s %-3s %6s %6s %8s  %-*s",
		"PID", "USER", "ST", "CPU%", "MEM%", "RSS", cmdW, "COMMAND")
	lines := []string{tableHeaderStyle.Width(w).Render(hdr)}

	if len(rows) == 0 {
		lines = append(lines, mutedStyle.Render("  No matching processes"))
		return lines
	}

	end := m.scrollOff + visRows
	if end > len(rows) {
		end = len(rows)
	}

	for i := m.scrollOff; i < end; i++ {
		p := rows[i]
		cpuStr := fmt.Sprintf("%5.1f%%", p.CPUPct)
		memStr := fmt.Sprintf("%5.1f%%", p.MemPct)
		rssStr := FormatKB(p.RSSKB)
		cmd := Truncate(p.Cmdline, cmdW)
		user := Truncate(p.User, 10)

		if i == m.cursor {
			rowStr := fmt.Sprintf("%-7d %-10s %-3s %6s %6s %8s  %-*s",
				p.PID, user, p.State, cpuStr, memStr, rssStr, cmdW, cmd)
			lines = append(lines, selectedRowStyle.Width(w).Render(rowStr))
		} else {
			cpuStyled := lipgloss.NewStyle().Foreground(ThresholdColor(p.CPUPct)).Render(fmt.Sprintf("%6s", cpuStr))
			rowStr := fmt.Sprintf("%-7d %-10s %s  %s %6s %8s  %-*s",
				p.PID, user, StateBadge(p.State), cpuStyled, memStr, rssStr, cmdW, cmd)
			lines = append(lines, rowStr)
		}
	}
	return lines
}

func (m Model) renderSocketRows(w, visRows int) []string {
	rows := m.filteredSockets()
	addrW := (w - 44) / 2
	if addrW < 15 {
		addrW = 15
	}
	// Fixed widths: PROTO(5) + STATE(12) + PID(7) + 5 spaces between 6 columns = 29,
	// leave 1 column margin so rows never wrap inside Lip Gloss.
	procW := w - 30 - addrW*2
	if procW < 10 {
		procW = 10
	}

	hdr := fmt.Sprintf("%-5s %-*s %-*s %-12s %-7s %-*s",
		"PROTO", addrW, "LOCAL", addrW, "REMOTE", "STATE", "PID", procW, "PROCESS")
	lines := []string{tableHeaderStyle.Width(w).Render(hdr)}

	if len(rows) == 0 {
		lines = append(lines, mutedStyle.Render("  No matching sockets"))
		return lines
	}

	end := m.scrollOff + visRows
	if end > len(rows) {
		end = len(rows)
	}

	for i := m.scrollOff; i < end; i++ {
		s := rows[i]
		local := Truncate(s.LocalEndpoint(), addrW)
		remote := Truncate(s.RemoteEndpoint(), addrW)
		pidStr := "-"
		if s.PID > 0 {
			pidStr = fmt.Sprintf("%d", s.PID)
		}
		procName := Truncate(s.Process, procW)

		if i == m.cursor {
			rowStr := fmt.Sprintf("%-5s %-*s %-*s %-12s %-7s %-*s",
				s.Proto, addrW, local, addrW, remote, s.State, pidStr, procW, procName)
			lines = append(lines, selectedRowStyle.Width(w).Render(rowStr))
		} else {
			padState := s.State + strings.Repeat(" ", maxInt(0, 12-len(s.State)))
			rowStr := fmt.Sprintf("%-5s %-*s %-*s %s %-7s %-*s",
				s.Proto, addrW, local, addrW, remote, StateBadge(s.State)+padState[len(s.State):], pidStr, procW, procName)
			lines = append(lines, rowStr)
		}
	}
	return lines
}

func (m Model) renderFooter(w int) string {
	hints := []string{
		footerKeyStyle.Render("↑/↓") + mutedStyle.Render(" nav"),
		footerKeyStyle.Render("Tab") + mutedStyle.Render(" switch"),
		footerKeyStyle.Render("/") + mutedStyle.Render(" filter"),
		footerKeyStyle.Render("c/m/p/n") + mutedStyle.Render(" sort"),
		footerKeyStyle.Render("Enter") + mutedStyle.Render(" details"),
		footerKeyStyle.Render("k") + mutedStyle.Render(" SIGTERM"),
		footerKeyStyle.Render("Space") + mutedStyle.Render(" pause"),
		footerKeyStyle.Render("+/-") + mutedStyle.Render(" rate"),
		footerKeyStyle.Render("q") + mutedStyle.Render(" quit"),
	}
	line := " " + strings.Join(hints, "  ")
	if m.statusMsg != "" {
		line += "   " + lipgloss.NewStyle().Foreground(colorAmber).Render(m.statusMsg)
	}
	return line
}

func (m Model) renderDetailModal(p proc.ProcessInfo) string {
	body := strings.Join([]string{
		cardTitleStyle.Render(fmt.Sprintf("Process Details — %s (PID %d)", p.Name, p.PID)),
		"",
		fmt.Sprintf("User:     %s", p.User),
		fmt.Sprintf("PPID:     %d", p.PPID),
		fmt.Sprintf("State:    %s", p.State),
		fmt.Sprintf("Threads:  %d", p.Threads),
		fmt.Sprintf("CPU:      %.2f%%", p.CPUPct),
		fmt.Sprintf("Memory:   %s (%.2f%%)", FormatKB(p.RSSKB), p.MemPct),
		fmt.Sprintf("Command:  %s", Truncate(p.Cmdline, 64)),
		"",
		mutedStyle.Render("Press Esc or Enter to close"),
	}, "\n")
	return modalStyle.Render(body)
}

func (m Model) renderKillModal() string {
	body := strings.Join([]string{
		lipgloss.NewStyle().Bold(true).Foreground(colorRed).Render("Confirm SIGTERM"),
		"",
		fmt.Sprintf("Send SIGTERM to process %q (PID %d)?", m.killTarget.Name, m.killTarget.PID),
		"",
		footerKeyStyle.Render("y") + " confirm   " + footerKeyStyle.Render("n / Esc") + " cancel",
	}, "\n")
	return dangerModalStyle.Render(body)
}

func (m Model) renderOverlay(bg, modal string) string {
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, modal,
		lipgloss.WithWhitespaceChars(" "),
		lipgloss.WithWhitespaceStyle(lipgloss.NewStyle().Foreground(colorBorder)),
	)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
