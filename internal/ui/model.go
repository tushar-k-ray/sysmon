package ui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/tushar-k-ray/sysmon/internal/proc"
)

const (
	tabProcesses = 0
	tabSockets   = 1
)

type SortKey int

const (
	SortCPU SortKey = iota
	SortMem
	SortPID
	SortName
)

type tickMsg time.Time

type snapshotMsg struct {
	stats     proc.SystemStats
	processes []proc.ProcessInfo
	nextTicks map[int]uint64
	sockets   []proc.SocketInfo
	net       proc.NetCounters
	sampledAt time.Time
	err       error
}

// Model holds all state for the sysmon Bubble Tea application.
type Model struct {
	interval   time.Duration
	paused     bool
	width      int
	height     int
	activeTab  int
	sortKey    SortKey
	sortDesc   bool
	cursor     int
	scrollOff  int
	filtering  bool
	filter     textinput.Model
	showDetail bool
	confirmKill bool
	killTarget proc.ProcessInfo
	statusMsg  string

	stats      proc.SystemStats
	prevStats  *proc.SystemStats
	prevTicks  map[int]uint64
	prevNet    proc.NetCounters
	hasPrevNet bool
	lastSample time.Time

	cpuHistory []float64
	processes  []proc.ProcessInfo
	sockets    []proc.SocketInfo
}

// NewModel creates an initialized sysmon Model.
func NewModel(interval time.Duration) Model {
	if interval < 250*time.Millisecond {
		interval = 250 * time.Millisecond
	}
	ti := textinput.New()
	ti.Placeholder = "filter by name, PID, port, state..."
	ti.CharLimit = 64
	ti.Width = 32

	return Model{
		interval:   interval,
		sortKey:    SortCPU,
		sortDesc:   true,
		filter:     ti,
		cpuHistory: make([]float64, 0, 60),
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.collectCmd(), m.tickCmd())
}

func (m Model) tickCmd() tea.Cmd {
	return tea.Tick(m.interval, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func (m Model) collectCmd() tea.Cmd {
	prevStats := m.prevStats
	prevTicks := m.prevTicks
	prevNet := m.prevNet
	hasPrevNet := m.hasPrevNet
	lastSample := m.lastSample

	return func() tea.Msg {
		now := time.Now()
		stats, err := proc.ReadSystemStats(prevStats)
		if err != nil {
			return snapshotMsg{err: err}
		}

		var totalCPUDelta uint64
		if prevStats != nil && stats.RawAggCPU.Total() >= prevStats.RawAggCPU.Total() {
			totalCPUDelta = stats.RawAggCPU.Total() - prevStats.RawAggCPU.Total()
		}

		procs, nextTicks, err := proc.ReadProcesses(prevTicks, totalCPUDelta, stats.MemTotalKB, len(stats.RawCores))
		if err != nil {
			return snapshotMsg{err: err}
		}

		sockets := proc.ReadSockets(procs)
		netCounters, netErr := proc.ReadNetCounters()
		if netErr == nil && hasPrevNet {
			dt := now.Sub(lastSample).Seconds()
			if dt > 0 {
				if netCounters.RxBytes >= prevNet.RxBytes {
					stats.NetRxBps = float64(netCounters.RxBytes-prevNet.RxBytes) / dt
				}
				if netCounters.TxBytes >= prevNet.TxBytes {
					stats.NetTxBps = float64(netCounters.TxBytes-prevNet.TxBytes) / dt
				}
			}
		}

		return snapshotMsg{
			stats:     stats,
			processes: procs,
			nextTicks: nextTicks,
			sockets:   sockets,
			net:       netCounters,
			sampledAt: now,
		}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tickMsg:
		if m.paused {
			return m, m.tickCmd()
		}
		return m, tea.Batch(m.collectCmd(), m.tickCmd())

	case snapshotMsg:
		if msg.err != nil {
			m.statusMsg = fmt.Sprintf("read error: %v", msg.err)
			return m, nil
		}
		statsCopy := msg.stats
		m.stats = msg.stats
		m.prevStats = &statsCopy
		m.prevTicks = msg.nextTicks
		m.prevNet = msg.net
		m.hasPrevNet = true
		m.lastSample = msg.sampledAt

		m.cpuHistory = append(m.cpuHistory, msg.stats.CPUTotal)
		if len(m.cpuHistory) > 60 {
			m.cpuHistory = m.cpuHistory[len(m.cpuHistory)-60:]
		}

		m.processes = msg.processes
		m.sockets = msg.sockets
		m.clampCursor()
		return m, nil

	case tea.MouseMsg:
		return m.handleMouse(msg)

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	if m.filtering {
		var cmd tea.Cmd
		m.filter, cmd = m.filter.Update(msg)
		m.clampCursor()
		return m, cmd
	}
	return m, nil
}

func (m Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		m.moveCursor(-3)
	case tea.MouseButtonWheelDown:
		m.moveCursor(3)
	case tea.MouseButtonLeft:
		if msg.Action == tea.MouseActionPress {
			// Tab bar sits right above the main table; clicking left/right halves switches tabs
			if m.width > 0 && msg.Y >= 9 && msg.Y <= 15 {
				if msg.X < 24 {
					m.activeTab = tabProcesses
					m.cursor = 0
					m.scrollOff = 0
				} else if msg.X < 48 {
					m.activeTab = tabSockets
					m.cursor = 0
					m.scrollOff = 0
				}
			}
		}
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	if m.confirmKill {
		switch key {
		case "y", "Y":
			err := syscall.Kill(m.killTarget.PID, syscall.SIGTERM)
			if err != nil {
				m.statusMsg = fmt.Sprintf("SIGTERM %d failed: %v", m.killTarget.PID, err)
			} else {
				m.statusMsg = fmt.Sprintf("Sent SIGTERM to %s (PID %d)", m.killTarget.Name, m.killTarget.PID)
			}
			m.confirmKill = false
			return m, m.collectCmd()
		case "n", "N", "esc":
			m.confirmKill = false
			m.statusMsg = "Kill cancelled"
			return m, nil
		}
		return m, nil
	}

	if m.showDetail {
		if key == "esc" || key == "enter" || key == "q" {
			m.showDetail = false
		}
		return m, nil
	}

	if m.filtering {
		switch key {
		case "enter", "esc":
			m.filtering = false
			m.filter.Blur()
			if key == "esc" {
				m.filter.SetValue("")
			}
			m.clampCursor()
			return m, nil
		default:
			var cmd tea.Cmd
			m.filter, cmd = m.filter.Update(msg)
			m.cursor = 0
			m.scrollOff = 0
			return m, cmd
		}
	}

	switch key {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "tab":
		m.activeTab = (m.activeTab + 1) % 2
		m.cursor = 0
		m.scrollOff = 0
	case "1":
		m.activeTab = tabProcesses
		m.cursor = 0
		m.scrollOff = 0
	case "2":
		m.activeTab = tabSockets
		m.cursor = 0
		m.scrollOff = 0
	case "/":
		m.filtering = true
		m.filter.Focus()
		return m, textinput.Blink
	case "esc":
		if m.filter.Value() != "" {
			m.filter.SetValue("")
			m.clampCursor()
		}
		m.statusMsg = ""
	case " ":
		m.paused = !m.paused
	case "+", "=":
		if m.interval > 500*time.Millisecond {
			m.interval -= 250 * time.Millisecond
		}
	case "-":
		if m.interval < 5*time.Second {
			m.interval += 250 * time.Millisecond
		}
	case "c":
		m.toggleSort(SortCPU)
	case "m":
		m.toggleSort(SortMem)
	case "p":
		m.toggleSort(SortPID)
	case "n":
		m.toggleSort(SortName)
	case "up":
		m.moveCursor(-1)
	case "down":
		m.moveCursor(1)
	case "pgup":
		m.moveCursor(-m.tableVisibleRows())
	case "pgdown":
		m.moveCursor(m.tableVisibleRows())
	case "home", "g":
		m.cursor = 0
		m.scrollOff = 0
	case "end", "G":
		n := m.currentRowCount()
		if n > 0 {
			m.cursor = n - 1
			m.ensureCursorVisible()
		}
	case "enter":
		if m.activeTab == tabProcesses {
			rows := m.filteredProcesses()
			if m.cursor >= 0 && m.cursor < len(rows) {
				m.showDetail = true
			}
		}
	case "k":
		if m.activeTab == tabProcesses {
			rows := m.filteredProcesses()
			if m.cursor >= 0 && m.cursor < len(rows) {
				m.killTarget = rows[m.cursor]
				m.confirmKill = true
			}
		}
	}

	return m, nil
}

func (m *Model) toggleSort(key SortKey) {
	if m.sortKey == key {
		m.sortDesc = !m.sortDesc
	} else {
		m.sortKey = key
		m.sortDesc = (key == SortCPU || key == SortMem)
	}
}

func (m *Model) moveCursor(delta int) {
	n := m.currentRowCount()
	if n == 0 {
		m.cursor = 0
		m.scrollOff = 0
		return
	}
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= n {
		m.cursor = n - 1
	}
	m.ensureCursorVisible()
}

func (m *Model) clampCursor() {
	n := m.currentRowCount()
	if n == 0 {
		m.cursor = 0
		m.scrollOff = 0
		return
	}
	if m.cursor >= n {
		m.cursor = n - 1
	}
	m.ensureCursorVisible()
}

func (m *Model) ensureCursorVisible() {
	vis := m.tableVisibleRows()
	if vis <= 0 {
		return
	}
	if m.cursor < m.scrollOff {
		m.scrollOff = m.cursor
	}
	if m.cursor >= m.scrollOff+vis {
		m.scrollOff = m.cursor - vis + 1
	}
}

func (m Model) tableVisibleRows() int {
	// Approximate overhead: header(3) + metrics cards(~10) + tabs(2) + table header(2) + borders(2) + footer(2)
	avail := m.height - 20
	if avail < 5 {
		return 5
	}
	return avail
}

func (m Model) currentRowCount() int {
	if m.activeTab == tabProcesses {
		return len(m.filteredProcesses())
	}
	return len(m.filteredSockets())
}

func (m Model) filteredProcesses() []proc.ProcessInfo {
	q := strings.ToLower(strings.TrimSpace(m.filter.Value()))
	out := make([]proc.ProcessInfo, 0, len(m.processes))
	for _, p := range m.processes {
		if q != "" {
			pidStr := strconv.Itoa(p.PID)
			if !strings.Contains(strings.ToLower(p.Name), q) &&
				!strings.Contains(strings.ToLower(p.User), q) &&
				!strings.Contains(strings.ToLower(p.Cmdline), q) &&
				!strings.Contains(pidStr, q) {
				continue
			}
		}
		out = append(out, p)
	}

	sort.Slice(out, func(i, j int) bool {
		var less bool
		switch m.sortKey {
		case SortCPU:
			if out[i].CPUPct == out[j].CPUPct {
				less = out[i].PID < out[j].PID
			} else {
				less = out[i].CPUPct < out[j].CPUPct
			}
		case SortMem:
			if out[i].RSSKB == out[j].RSSKB {
				less = out[i].PID < out[j].PID
			} else {
				less = out[i].RSSKB < out[j].RSSKB
			}
		case SortPID:
			less = out[i].PID < out[j].PID
		case SortName:
			less = strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		}
		if m.sortDesc {
			return !less
		}
		return less
	})

	return out
}

func (m Model) filteredSockets() []proc.SocketInfo {
	q := strings.ToLower(strings.TrimSpace(m.filter.Value()))
	out := make([]proc.SocketInfo, 0, len(m.sockets))
	for _, s := range m.sockets {
		if q != "" {
			pidStr := strconv.Itoa(s.PID)
			if !strings.Contains(strings.ToLower(s.Proto), q) &&
				!strings.Contains(strings.ToLower(s.LocalEndpoint()), q) &&
				!strings.Contains(strings.ToLower(s.RemoteEndpoint()), q) &&
				!strings.Contains(strings.ToLower(s.State), q) &&
				!strings.Contains(strings.ToLower(s.Process), q) &&
				!strings.Contains(pidStr, q) {
				continue
			}
		}
		out = append(out, s)
	}

	// Put LISTEN & ESTABLISHED first, then sort by local port
	sort.Slice(out, func(i, j int) bool {
		ri, rj := stateRank(out[i].State), stateRank(out[j].State)
		if ri != rj {
			return ri < rj
		}
		if out[i].LocalPort != out[j].LocalPort {
			return out[i].LocalPort < out[j].LocalPort
		}
		return out[i].PID < out[j].PID
	})

	return out
}

func stateRank(s string) int {
	switch s {
	case "LISTEN":
		return 0
	case "ESTABLISHED":
		return 1
	case "UNCONN":
		return 2
	default:
		return 3
	}
}
