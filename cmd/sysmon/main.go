package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/tushar-k-ray/sysmon/internal/ui"
)

const version = "0.1.0"

func main() {
	interval := flag.Duration("interval", time.Second, "refresh interval (e.g. 500ms, 1s, 2s)")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("sysmon v%s\n", version)
		return
	}

	p := tea.NewProgram(ui.NewModel(*interval))

	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "sysmon error: %v\n", err)
		os.Exit(1)
	}
}
