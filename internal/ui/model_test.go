package ui

import (
	"slices"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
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

func updateProcessTestModel(model Model, keys ...tea.KeyMsg) Model {
	for _, key := range keys {
		updated, _ := model.Update(key)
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
				model = updateProcessTestModel(model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}})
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
				tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}},
				tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}},
				tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(tt.query)},
			)
			assertProcessOrder(t, model, tt.want)

			model = updateProcessTestModel(model, tea.KeyMsg{Type: tea.KeyEnter})
			assertProcessOrder(t, model, tt.want)

			model = updateProcessTestModel(model, tea.KeyMsg{Type: tea.KeyEsc})
			assertProcessOrder(t, model, []int{31, 52, 104, 200})
		})
	}
}
