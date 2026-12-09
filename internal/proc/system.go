package proc

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// CPUTimes holds raw kernel jiffies from /proc/stat.
type CPUTimes struct {
	User    uint64
	Nice    uint64
	System  uint64
	Idle    uint64
	IOWait  uint64
	IRQ     uint64
	SoftIRQ uint64
	Steal   uint64
}

// Total returns the sum of all CPU jiffies.
func (c CPUTimes) Total() uint64 {
	return c.User + c.Nice + c.System + c.Idle + c.IOWait + c.IRQ + c.SoftIRQ + c.Steal
}

// Busy returns non-idle CPU jiffies.
func (c CPUTimes) Busy() uint64 {
	return c.Total() - c.Idle - c.IOWait
}

// CalcCPUUsage computes percentage (0-100) between two CPUTimes snapshots.
func CalcCPUUsage(prev, curr CPUTimes) float64 {
	totalDelta := curr.Total() - prev.Total()
	if totalDelta == 0 {
		return 0
	}
	busyDelta := curr.Busy() - prev.Busy()
	pct := (float64(busyDelta) / float64(totalDelta)) * 100.0
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

// SystemStats holds aggregate system metrics for a single snapshot.
type SystemStats struct {
	Hostname   string
	Uptime     time.Duration
	Load1      float64
	Load5      float64
	Load15     float64
	CPUTotal   float64
	CPUCores   []float64
	MemTotalKB uint64
	MemUsedKB  uint64
	MemAvailKB uint64
	SwapTotalKB uint64
	SwapUsedKB  uint64
	NetRxBps   float64
	NetTxBps   float64
	RawAggCPU  CPUTimes
	RawCores   []CPUTimes
}

// MemPercent returns RAM utilization percentage (0-100).
func (s SystemStats) MemPercent() float64 {
	if s.MemTotalKB == 0 {
		return 0
	}
	return float64(s.MemUsedKB) / float64(s.MemTotalKB) * 100.0
}

// SwapPercent returns Swap utilization percentage (0-100).
func (s SystemStats) SwapPercent() float64 {
	if s.SwapTotalKB == 0 {
		return 0
	}
	return float64(s.SwapUsedKB) / float64(s.SwapTotalKB) * 100.0
}

// ParseProcStat parses /proc/stat content into aggregate and per-core CPUTimes.
func ParseProcStat(content string) (CPUTimes, []CPUTimes, error) {
	var agg CPUTimes
	var cores []CPUTimes
	foundAgg := false

	scanner := bufio.NewScanner(strings.NewReader(content))
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "cpu") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		ct, err := parseCPUFields(fields[1:])
		if err != nil {
			continue
		}
		if fields[0] == "cpu" {
			agg = ct
			foundAgg = true
		} else if strings.HasPrefix(fields[0], "cpu") {
			cores = append(cores, ct)
		}
	}
	if !foundAgg {
		return agg, nil, fmt.Errorf("aggregate cpu line not found in /proc/stat")
	}
	return agg, cores, nil
}

func parseCPUFields(fields []string) (CPUTimes, error) {
	var vals [8]uint64
	for i := 0; i < len(fields) && i < len(vals); i++ {
		v, err := strconv.ParseUint(fields[i], 10, 64)
		if err != nil {
			return CPUTimes{}, err
		}
		vals[i] = v
	}
	return CPUTimes{
		User:    vals[0],
		Nice:    vals[1],
		System:  vals[2],
		Idle:    vals[3],
		IOWait:  vals[4],
		IRQ:     vals[5],
		SoftIRQ: vals[6],
		Steal:   vals[7],
	}, nil
}

// ParseMemInfo parses /proc/meminfo content into total/used/available RAM and Swap (in KB).
func ParseMemInfo(content string) (memTotal, memUsed, memAvail, swapTotal, swapUsed uint64) {
	var swapFree uint64
	var memFree, buffers, cached uint64
	hasAvail := false

	scanner := bufio.NewScanner(strings.NewReader(content))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		val, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			continue
		}
		switch fields[0] {
		case "MemTotal:":
			memTotal = val
		case "MemAvailable:":
			memAvail = val
			hasAvail = true
		case "MemFree:":
			memFree = val
		case "Buffers:":
			buffers = val
		case "Cached:":
			cached = val
		case "SwapTotal:":
			swapTotal = val
		case "SwapFree:":
			swapFree = val
		}
	}
	if !hasAvail {
		memAvail = memFree + buffers + cached
	}
	if memTotal >= memAvail {
		memUsed = memTotal - memAvail
	}
	if swapTotal >= swapFree {
		swapUsed = swapTotal - swapFree
	}
	return memTotal, memUsed, memAvail, swapTotal, swapUsed
}

// ReadSystemStats collects current system CPU, memory, load, and uptime.
func ReadSystemStats(prev *SystemStats) (SystemStats, error) {
	var stats SystemStats

	if host, err := os.Hostname(); err == nil {
		stats.Hostname = host
	} else {
		stats.Hostname = "linux"
	}

	if statBytes, err := os.ReadFile("/proc/stat"); err == nil {
		agg, cores, err := ParseProcStat(string(statBytes))
		if err == nil {
			stats.RawAggCPU = agg
			stats.RawCores = cores
			if prev != nil && prev.RawAggCPU.Total() > 0 {
				stats.CPUTotal = CalcCPUUsage(prev.RawAggCPU, agg)
				stats.CPUCores = make([]float64, len(cores))
				for i := range cores {
					if i < len(prev.RawCores) {
						stats.CPUCores[i] = CalcCPUUsage(prev.RawCores[i], cores[i])
					}
				}
			}
		}
	} else {
		return stats, fmt.Errorf("read /proc/stat: %w", err)
	}

	if memBytes, err := os.ReadFile("/proc/meminfo"); err == nil {
		stats.MemTotalKB, stats.MemUsedKB, stats.MemAvailKB, stats.SwapTotalKB, stats.SwapUsedKB = ParseMemInfo(string(memBytes))
	}

	if loadBytes, err := os.ReadFile("/proc/loadavg"); err == nil {
		fields := strings.Fields(string(loadBytes))
		if len(fields) >= 3 {
			stats.Load1, _ = strconv.ParseFloat(fields[0], 64)
			stats.Load5, _ = strconv.ParseFloat(fields[1], 64)
			stats.Load15, _ = strconv.ParseFloat(fields[2], 64)
		}
	}

	if upBytes, err := os.ReadFile("/proc/uptime"); err == nil {
		fields := strings.Fields(string(upBytes))
		if len(fields) >= 1 {
			if secs, err := strconv.ParseFloat(fields[0], 64); err == nil {
				stats.Uptime = time.Duration(secs * float64(time.Second))
			}
		}
	}

	return stats, nil
}
