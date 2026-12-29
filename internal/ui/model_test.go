package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/tushar-k-ray/sysmon/internal/proc"
)

func newProcessTestModel() Model {
	model := NewModel(time.Second)
	snapshot := snapshotMsg{processes: []proc.ProcessInfo{
		{PID: 200, Name: "Worker", User: "daemon", Cmdline: "/usr/bin/scheduler", CPUPct: 40, RSSKB: 300},
		{PID: 31, Name: "alpha", User: "root", Cmdline: "/usr/bin/api --mode=canary", CPUPct: 20, RSSKB: 500},
		{PID: 104, Name: "worker", User: "Alice", Cmdline: "/opt/sysmon", CPUPct: 40, RSSKB: 100},
		{PID: 52, Name: "Zulu", User: "Alice", Cmdline: "/usr/bin/logger", CPUPct: 5, RSSKB: 500},
	}}
	updated, _ := model.Update(snapshot)
	return updated.(Model)
}

func updateProcessTestModel(model Model, messages ...tea.Msg) Model {
	for _, msg := range messages {
		updated, _ := model.Update(msg)
		model = updated.(Model)
	}
	return model
}

func assertProcessOrder(t *testing.T, model Model, want []int) {
	t.Helper()
	rows := model.filteredProcesses()
	got := make([]int, 0, len(rows))
	for _, row := range rows {
		got = append(got, row.PID)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("displayed PIDs = %v, want %v", got, want)
	}
}

func TestProcessSorting(t *testing.T) {
	tests := []struct {
		name string
		keys string
		want []int
	}{
		{name: "default CPU descending", want: []int{200, 104, 31, 52}},
		{name: "CPU ascending", keys: "c", want: []int{52, 31, 104, 200}},
		{name: "CPU descending after switching keys", keys: "pmc", want: []int{200, 104, 31, 52}},
		{name: "memory descending", keys: "m", want: []int{52, 31, 200, 104}},
		{name: "memory ascending", keys: "mm", want: []int{104, 200, 31, 52}},
		{name: "PID ascending", keys: "p", want: []int{31, 52, 104, 200}},
		{name: "PID descending", keys: "pp", want: []int{200, 104, 52, 31}},
		{name: "name ascending with case-insensitive ties", keys: "n", want: []int{31, 104, 200, 52}},
		{name: "name descending with case-insensitive ties", keys: "nn", want: []int{52, 200, 104, 31}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := newProcessTestModel()
			snapshot := slices.Clone(model.processes)
			for _, key := range tt.keys {
				model = updateProcessTestModel(model, tea.KeyPressMsg{Code: key, Text: string(key)})
			}
			assertProcessOrder(t, model, tt.want)
			if !slices.Equal(model.processes, snapshot) {
				t.Fatal("sorting changed the process snapshot")
			}
		})
	}
}

func TestProcessFiltering(t *testing.T) {
	tests := []struct {
		name  string
		query string
		want  []int
	}{
		{name: "name ignores case and surrounding whitespace", query: "  WoRk  ", want: []int{104, 200}},
		{name: "user", query: "aLiCe", want: []int{52, 104}},
		{name: "command line", query: "--mode=CANARY", want: []int{31}},
		{name: "partial PID", query: "04", want: []int{104}},
		{name: "no match", query: "missing"},
		{name: "whitespace only", query: "   ", want: []int{31, 52, 104, 200}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := updateProcessTestModel(newProcessTestModel(),
				tea.KeyPressMsg{Code: 'p', Text: "p"},
				tea.KeyPressMsg{Code: '/', Text: "/"},
			)
			for _, key := range tt.query {
				model = updateProcessTestModel(model, tea.KeyPressMsg{Code: key, Text: string(key)})
			}
			assertProcessOrder(t, model, tt.want)

			model = updateProcessTestModel(model, tea.KeyPressMsg{Code: tea.KeyEnter})
			assertProcessOrder(t, model, tt.want)

			model = updateProcessTestModel(model, tea.KeyPressMsg{Code: tea.KeyEscape})
			assertProcessOrder(t, model, []int{31, 52, 104, 200})
		})
	}
}

func TestTerminalControls(t *testing.T) {
	model := updateProcessTestModel(newProcessTestModel(), tea.WindowSizeMsg{Width: 100, Height: 30})
	view := model.View()
	if !view.AltScreen || view.MouseMode != tea.MouseModeCellMotion || !strings.Contains(view.Content, "Processes") {
		t.Fatal("expected the process view to request the alternate screen and mouse events")
	}

	model = updateProcessTestModel(model, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if !model.paused {
		t.Fatal("Space did not pause updates")
	}
	model = updateProcessTestModel(model, tea.KeyReleaseMsg{Code: tea.KeySpace})
	if !model.paused {
		t.Fatal("releasing Space changed the pause state")
	}
	model = updateProcessTestModel(model, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if model.paused {
		t.Fatal("Space did not resume updates")
	}

	model = updateProcessTestModel(model, tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if model.cursor != 3 {
		t.Fatalf("cursor after scrolling down = %d, want 3", model.cursor)
	}
	model = updateProcessTestModel(model, tea.MouseClickMsg{X: 25, Y: 10, Button: tea.MouseLeft})
	if model.activeTab != tabSockets || model.cursor != 0 {
		t.Fatal("clicking the Sockets tab did not switch tabs and reset the cursor")
	}
}

func TestProcessFilterPaste(t *testing.T) {
	model := updateProcessTestModel(newProcessTestModel(),
		tea.KeyPressMsg{Code: '/', Text: "/"},
		tea.MouseWheelMsg{Button: tea.MouseWheelDown},
		tea.PasteMsg{Content: "WoRk"},
	)
	assertProcessOrder(t, model, []int{200, 104})
	if model.cursor != 0 {
		t.Fatalf("cursor after pasting = %d, want 0", model.cursor)
	}
}

func TestSocketRowsDoNotWrap(t *testing.T) {
	model := NewModel(time.Second)
	model.activeTab = tabSockets
	model.sockets = []proc.SocketInfo{
		{
			Proto:      "tcp6",
			LocalAddr:  "2409:40e6:43e:5b8e:60c0:a2c4:1b4f:72bc",
			LocalPort:  443,
			RemoteAddr: "2001:4860:4842:400::",
			RemotePort: 443,
			State:      "ESTABLISHED",
			PID:        41490,
			Process:    "language_server_linux_x64",
		},
	}
	for _, w := range []int{80, 100, 114, 128} {
		model.width = w
		model.height = 30
		headerLines := strings.Split(model.renderHeader(w), "\n")
		if len(headerLines) != 3 {
			t.Fatalf("width=%d header wrapped: got %d lines, want 3", w, len(headerLines))
		}
		lines := model.renderSocketRows(w-6, 10)
		for i, line := range lines {
			if got := lipgloss.Width(line); got > w-6 {
				t.Fatalf("width=%d line %d exceeds inner width: got %d > %d", w, i, got, w-6)
			}
		}
		// Border(2) + header(1) + underline(1) + 1 socket row(1) = 5 lines total.
		cardLines := strings.Split(model.renderTableCard(w), "\n")
		if len(cardLines) != 5 {
			t.Fatalf("width=%d socket table card wrapped: got %d lines, want 5:\n%s", w, len(cardLines), strings.Join(cardLines, "\n"))
		}
	}
}
