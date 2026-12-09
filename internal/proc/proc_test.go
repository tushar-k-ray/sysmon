package proc

import (
	"math"
	"testing"
)

func TestParseProcStatAndCPUUsage(t *testing.T) {
	stat1 := `cpu  100 0 50 850 0 0 0 0
cpu0 50 0 25 425 0 0 0 0
cpu1 50 0 25 425 0 0 0 0
intr 12345`

	stat2 := `cpu  200 0 100 1700 0 0 0 0
cpu0 150 0 25 425 0 0 0 0
cpu1 50 0 75 875 0 0 0 0
intr 23456`

	agg1, cores1, err := ParseProcStat(stat1)
	if err != nil {
		t.Fatalf("ParseProcStat stat1 error: %v", err)
	}
	if len(cores1) != 2 {
		t.Fatalf("expected 2 cores, got %d", len(cores1))
	}

	agg2, cores2, err := ParseProcStat(stat2)
	if err != nil {
		t.Fatalf("ParseProcStat stat2 error: %v", err)
	}

	// agg1 total=1000 busy=150; agg2 total=2000 busy=300 => delta busy=150/1000 = 15%
	usage := CalcCPUUsage(agg1, agg2)
	if math.Abs(usage-15.0) > 0.01 {
		t.Errorf("expected 15.0%% agg CPU, got %.2f%%", usage)
	}

	// core0: total 500->600 (delta 100), busy 75->175 (delta 100) => 100%
	c0 := CalcCPUUsage(cores1[0], cores2[0])
	if math.Abs(c0-100.0) > 0.01 {
		t.Errorf("expected 100.0%% core0 CPU, got %.2f%%", c0)
	}
}

func TestParseMemInfo(t *testing.T) {
	meminfo := `MemTotal:       16384000 kB
MemFree:         2000000 kB
MemAvailable:    8192000 kB
Buffers:          500000 kB
Cached:          4000000 kB
SwapTotal:       4096000 kB
SwapFree:        3072000 kB
`
	mTot, mUsed, mAvail, sTot, sUsed := ParseMemInfo(meminfo)
	if mTot != 16384000 || mAvail != 8192000 || mUsed != 8192000 {
		t.Errorf("unexpected mem values: total=%d used=%d avail=%d", mTot, mUsed, mAvail)
	}
	if sTot != 4096000 || sUsed != 1024000 {
		t.Errorf("unexpected swap values: total=%d used=%d", sTot, sUsed)
	}
}

func TestParseProcPidStatWithSpacesAndParens(t *testing.T) {
	line := "4210 (Web (Content) Worker) S 1024 4210 1024 0 -1 4194304 100 0 0 0 250 50 0 0 20 0 12 0 12345 1048576 512 18446744073709551615 0 0 0 0 0 0 0 0 0 0 0 0 17 1 0 0 0 0 0"
	pid, comm, state, ppid, ticks, threads, err := ParseProcPidStat(line)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pid != 4210 {
		t.Errorf("expected pid 4210, got %d", pid)
	}
	if comm != "Web (Content) Worker" {
		t.Errorf("expected comm 'Web (Content) Worker', got %q", comm)
	}
	if state != "S" || ppid != 1024 || ticks != 300 || threads != 12 {
		t.Errorf("unexpected parsed fields: state=%s ppid=%d ticks=%d threads=%d", state, ppid, ticks, threads)
	}
}

func TestDecodeHexAddrAndParseProcNet(t *testing.T) {
	// 0100007F:1F90 -> 127.0.0.1:8080
	ip, port, err := DecodeHexAddr("0100007F:1F90")
	if err != nil {
		t.Fatalf("DecodeHexAddr IPv4 error: %v", err)
	}
	if ip != "127.0.0.1" || port != 8080 {
		t.Errorf("expected 127.0.0.1:8080, got %s:%d", ip, port)
	}

	// ::1:0050 -> 00000000000000000000000001000000:0050
	ip6, port6, err := DecodeHexAddr("00000000000000000000000001000000:0050")
	if err != nil {
		t.Fatalf("DecodeHexAddr IPv6 error: %v", err)
	}
	if ip6 != "::1" || port6 != 80 {
		t.Errorf("expected ::1:80, got %s:%d", ip6, port6)
	}

	tcpContent := `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000:1F90 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 98765 1 0000000000000000 100 0 0 10 0
   1: 0100007F:9A10 0100007F:1F90 01 00000000:00000000 00:00000000 00000000  1000        0 98766 1 0000000000000000 20 4 30 10 -1`

	socks := ParseProcNetFile("tcp", tcpContent)
	if len(socks) != 2 {
		t.Fatalf("expected 2 sockets, got %d", len(socks))
	}
	if socks[0].State != "LISTEN" || socks[0].LocalPort != 8080 || socks[0].Inode != "98765" {
		t.Errorf("unexpected first socket: %+v", socks[0])
	}
	if socks[1].State != "ESTABLISHED" || socks[1].RemotePort != 8080 {
		t.Errorf("unexpected second socket: %+v", socks[1])
	}
}

func TestParseProcNetDev(t *testing.T) {
	netDev := `Inter-|   Receive                                                |  Transmit
 face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed
    lo: 1000000    1000    0    0    0     0          0         0  1000000    1000    0    0    0     0       0          0
  eth0: 5000000    4000    0    0    0     0          0         0  2500000    3000    0    0    0     0       0          0
 wlan0:  500000     400    0    0    0     0          0         0   100000     100    0    0    0     0       0          0`

	c := ParseProcNetDev(netDev)
	if c.RxBytes != 5500000 || c.TxBytes != 2600000 {
		t.Errorf("expected rx=5500000 tx=2600000, got rx=%d tx=%d", c.RxBytes, c.TxBytes)
	}
}
