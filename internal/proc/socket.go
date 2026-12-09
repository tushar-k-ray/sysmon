package proc

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// SocketInfo represents an open TCP/UDP socket from /proc/net/*.
type SocketInfo struct {
	Proto      string
	LocalAddr  string
	LocalPort  uint16
	RemoteAddr string
	RemotePort uint16
	State      string
	Inode      string
	PID        int
	Process    string
}

// LocalEndpoint returns formatted local ip:port.
func (s SocketInfo) LocalEndpoint() string {
	return formatEndpoint(s.LocalAddr, s.LocalPort)
}

// RemoteEndpoint returns formatted remote ip:port.
func (s SocketInfo) RemoteEndpoint() string {
	return formatEndpoint(s.RemoteAddr, s.RemotePort)
}

func formatEndpoint(ip string, port uint16) string {
	if strings.Contains(ip, ":") {
		return fmt.Sprintf("[%s]:%d", ip, port)
	}
	return fmt.Sprintf("%s:%d", ip, port)
}

var tcpStates = map[string]string{
	"01": "ESTABLISHED",
	"02": "SYN_SENT",
	"03": "SYN_RECV",
	"04": "FIN_WAIT1",
	"05": "FIN_WAIT2",
	"06": "TIME_WAIT",
	"07": "CLOSE",
	"08": "CLOSE_WAIT",
	"09": "LAST_ACK",
	"0A": "LISTEN",
	"0B": "CLOSING",
}

// DecodeHexAddr decodes /proc/net/{tcp,tcp6,udp,udp6} hex "ADDR:PORT".
func DecodeHexAddr(raw string) (string, uint16, error) {
	parts := strings.Split(raw, ":")
	if len(parts) != 2 {
		return "", 0, fmt.Errorf("invalid addr: %s", raw)
	}

	port64, err := strconv.ParseUint(parts[1], 16, 16)
	if err != nil {
		return "", 0, err
	}

	ipHex := parts[0]
	b, err := hex.DecodeString(ipHex)
	if err != nil {
		return "", 0, err
	}

	switch len(b) {
	case 4:
		// Little-endian 32-bit IPv4 word
		ip := net.IPv4(b[3], b[2], b[1], b[0])
		return ip.String(), uint16(port64), nil
	case 16:
		// Four little-endian 32-bit words
		out := make(net.IP, 16)
		for w := 0; w < 4; w++ {
			off := w * 4
			out[off+0] = b[off+3]
			out[off+1] = b[off+2]
			out[off+2] = b[off+1]
			out[off+3] = b[off+0]
		}
		return out.String(), uint16(port64), nil
	default:
		return "", 0, fmt.Errorf("unexpected hex ip length %d", len(b))
	}
}

// ParseProcNetFile parses a /proc/net/{tcp,tcp6,udp,udp6} file body.
func ParseProcNetFile(proto string, content string) []SocketInfo {
	var sockets []SocketInfo
	isUDP := strings.HasPrefix(proto, "udp")

	scanner := bufio.NewScanner(strings.NewReader(content))
	first := true
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if first {
			first = false
			continue
		}
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 10 {
			continue
		}

		localIP, localPort, err := DecodeHexAddr(fields[1])
		if err != nil {
			continue
		}
		remoteIP, remotePort, err := DecodeHexAddr(fields[2])
		if err != nil {
			continue
		}

		stateHex := strings.ToUpper(fields[3])
		state, ok := tcpStates[stateHex]
		if !ok {
			if isUDP && stateHex == "07" {
				state = "UNCONN"
			} else {
				state = stateHex
			}
		} else if isUDP && state == "CLOSE" {
			state = "UNCONN"
		}

		sockets = append(sockets, SocketInfo{
			Proto:      proto,
			LocalAddr:  localIP,
			LocalPort:  localPort,
			RemoteAddr: remoteIP,
			RemotePort: remotePort,
			State:      state,
			Inode:      fields[9],
		})
	}
	return sockets
}

type inodeOwner struct {
	PID     int
	Process string
}

// buildInodeMap scans /proc/<pid>/fd/* to map socket inodes to owning PIDs.
func buildInodeMap(procs []ProcessInfo) map[string]inodeOwner {
	m := make(map[string]inodeOwner, 256)
	for _, p := range procs {
		fdDir := fmt.Sprintf("/proc/%d/fd", p.PID)
		entries, err := os.ReadDir(fdDir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			target, err := os.Readlink(filepath.Join(fdDir, entry.Name()))
			if err != nil {
				continue
			}
			if strings.HasPrefix(target, "socket:[") && strings.HasSuffix(target, "]") {
				inode := target[len("socket:[") : len(target)-1]
				m[inode] = inodeOwner{PID: p.PID, Process: p.Name}
			}
		}
	}
	return m
}

// ReadSockets reads open TCP/UDP sockets and maps them to owning processes.
func ReadSockets(procs []ProcessInfo) []SocketInfo {
	sources := []struct {
		proto string
		path  string
	}{
		{"tcp", "/proc/net/tcp"},
		{"tcp6", "/proc/net/tcp6"},
		{"udp", "/proc/net/udp"},
		{"udp6", "/proc/net/udp6"},
	}

	inodes := buildInodeMap(procs)
	var all []SocketInfo

	for _, src := range sources {
		b, err := os.ReadFile(src.path)
		if err != nil {
			continue
		}
		list := ParseProcNetFile(src.proto, string(b))
		for i := range list {
			if owner, ok := inodes[list[i].Inode]; ok {
				list[i].PID = owner.PID
				list[i].Process = owner.Process
			} else {
				list[i].Process = "-"
			}
		}
		all = append(all, list...)
	}
	return all
}

// NetCounters holds cumulative RX/TX bytes across non-loopback interfaces.
type NetCounters struct {
	RxBytes uint64
	TxBytes uint64
}

// ParseProcNetDev parses /proc/net/dev and sums RX/TX bytes across non-loopback interfaces.
func ParseProcNetDev(content string) NetCounters {
	var total NetCounters
	scanner := bufio.NewScanner(strings.NewReader(content))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		colon := strings.IndexByte(line, ':')
		if colon < 0 {
			continue
		}
		iface := strings.TrimSpace(line[:colon])
		if iface == "lo" {
			continue
		}
		fields := strings.Fields(line[colon+1:])
		if len(fields) < 9 {
			continue
		}
		rx, _ := strconv.ParseUint(fields[0], 10, 64)
		tx, _ := strconv.ParseUint(fields[8], 10, 64)
		total.RxBytes += rx
		total.TxBytes += tx
	}
	return total
}

// ReadNetCounters reads /proc/net/dev.
func ReadNetCounters() (NetCounters, error) {
	b, err := os.ReadFile("/proc/net/dev")
	if err != nil {
		return NetCounters{}, err
	}
	return ParseProcNetDev(string(b)), nil
}
