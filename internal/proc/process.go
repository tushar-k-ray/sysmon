package proc

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// ProcessInfo represents a single running Linux process from /proc/<pid>.
type ProcessInfo struct {
	PID       int
	PPID      int
	Name      string
	State     string
	User      string
	CPUPct    float64
	MemPct    float64
	RSSKB     uint64
	Threads   int
	Cmdline   string
	TotalTicks uint64
}

var (
	uidCacheOnce sync.Once
	uidCache     map[string]string
)

func loadUIDMap() map[string]string {
	m := make(map[string]string)
	f, err := os.Open("/etc/passwd")
	if err != nil {
		return m
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Split(line, ":")
		if len(parts) >= 3 {
			m[parts[2]] = parts[0]
		}
	}
	return m
}

func lookupUsername(uid string) string {
	uidCacheOnce.Do(func() {
		uidCache = loadUIDMap()
	})
	if name, ok := uidCache[uid]; ok {
		return name
	}
	return uid
}

// ParseProcPidStat parses /proc/<pid>/stat content safely, even when comm contains spaces or ')'.
func ParseProcPidStat(content string) (pid int, comm string, state string, ppid int, totalTicks uint64, threads int, err error) {
	openIdx := strings.IndexByte(content, '(')
	closeIdx := strings.LastIndexByte(content, ')')
	if openIdx < 0 || closeIdx <= openIdx {
		return 0, "", "", 0, 0, 0, fmt.Errorf("malformed /proc/<pid>/stat")
	}

	pidStr := strings.TrimSpace(content[:openIdx])
	pid, err = strconv.Atoi(pidStr)
	if err != nil {
		return 0, "", "", 0, 0, 0, err
	}

	comm = content[openIdx+1 : closeIdx]
	rest := strings.Fields(content[closeIdx+1:])
	// After ") ", field index 0 is state (field 3 in proc(5)):
	// 0: state, 1: ppid, ..., 11: utime, 12: stime, ..., 17: num_threads
	if len(rest) < 18 {
		return 0, "", "", 0, 0, 0, fmt.Errorf("insufficient fields in /proc/<pid>/stat")
	}

	state = rest[0]
	ppid, _ = strconv.Atoi(rest[1])
	utime, _ := strconv.ParseUint(rest[11], 10, 64)
	stime, _ := strconv.ParseUint(rest[12], 10, 64)
	threads, _ = strconv.Atoi(rest[17])
	totalTicks = utime + stime
	return pid, comm, state, ppid, totalTicks, threads, nil
}

// ReadProcesses scans /proc for all active processes and computes CPU% against prevTicks and totalCPUDelta.
func ReadProcesses(prevTicks map[int]uint64, totalCPUDelta uint64, memTotalKB uint64, numCores int) ([]ProcessInfo, map[int]uint64, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, nil, fmt.Errorf("read /proc: %w", err)
	}

	if numCores < 1 {
		numCores = 1
	}

	nextTicks := make(map[int]uint64, len(entries))
	procs := make([]ProcessInfo, 0, 256)

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}

		pidDir := filepath.Join("/proc", entry.Name())
		statBytes, err := os.ReadFile(filepath.Join(pidDir, "stat"))
		if err != nil {
			continue
		}
		_, comm, state, ppid, ticks, threads, err := ParseProcPidStat(string(statBytes))
		if err != nil {
			continue
		}

		nextTicks[pid] = ticks

		var cpuPct float64
		if prev, ok := prevTicks[pid]; ok && totalCPUDelta > 0 && ticks >= prev {
			delta := ticks - prev
			cpuPct = (float64(delta) / float64(totalCPUDelta)) * 100.0 * float64(numCores)
			if cpuPct > 100.0*float64(numCores) {
				cpuPct = 100.0 * float64(numCores)
			}
		}

		uid, rssKB := readProcStatus(filepath.Join(pidDir, "status"))
		cmdline := readProcCmdline(filepath.Join(pidDir, "cmdline"), comm)

		var memPct float64
		if memTotalKB > 0 {
			memPct = float64(rssKB) / float64(memTotalKB) * 100.0
		}

		procs = append(procs, ProcessInfo{
			PID:        pid,
			PPID:       ppid,
			Name:       comm,
			State:      state,
			User:       lookupUsername(uid),
			CPUPct:     cpuPct,
			MemPct:     memPct,
			RSSKB:      rssKB,
			Threads:    threads,
			Cmdline:    cmdline,
			TotalTicks: ticks,
		})
	}

	return procs, nextTicks, nil
}

func readProcStatus(path string) (uid string, rssKB uint64) {
	f, err := os.Open(path)
	if err != nil {
		return "?", 0
	}
	defer f.Close()

	uid = "?"
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "Uid:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				uid = fields[1]
			}
		} else if strings.HasPrefix(line, "VmRSS:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				rssKB, _ = strconv.ParseUint(fields[1], 10, 64)
			}
		}
	}
	return uid, rssKB
}

func readProcCmdline(path string, fallback string) string {
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return "[" + fallback + "]"
	}
	s := strings.ReplaceAll(string(b), "\x00", " ")
	s = strings.TrimSpace(s)
	if s == "" {
		return "[" + fallback + "]"
	}
	return s
}
