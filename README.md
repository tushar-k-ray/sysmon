# sysmon — Linux System & Socket Monitor TUI

A modern, `btop`-inspired Linux system, process, and socket monitor written in **Go** using **Bubble Tea v2**, **Bubbles v2**, and **Lip Gloss v2**. Reads directly from `/proc` and `/proc/net` with zero external CLI shelling (`ps`, `ss`, `top`).

## Preview

### Processes View
![sysmon processes view](docs/preview.png)

### Sockets View (IPv4 / IPv6)
![sysmon sockets view](docs/sockets.png)

## Architecture

![sysmon architecture diagram](docs/architecture.png)

## Features

- **System & CPU Telemetry (`/proc/stat`, `/proc/meminfo`, `/proc/loadavg`)**:
  - Aggregate & per-core CPU bars with color-coded thresholds
  - Live rolling CPU% Unicode sparkline (`▁▂▃▄▅▆▇█`)
  - RAM & Swap usage bars
  - Live non-loopback network RX/TX throughput (`/proc/net/dev`)
- **Process Explorer (`/proc/<pid>/*`)**:
  - Sortable by `CPU%`, `MEM%`, `PID`, or `NAME`
  - Live substring filtering (`/`)
  - Process detail modal (`Enter`) & safe `SIGTERM` confirmation (`k`)
- **Socket Monitor (`/proc/net/{tcp,tcp6,udp,udp6}`)**:
  - Decodes IPv4/IPv6 hex endpoints and TCP states (`LISTEN`, `ESTABLISHED`, `TIME_WAIT`, etc.)
  - Maps socket inodes via `/proc/<pid>/fd/*` to display the owning PID and process name
- **Interactive UX**:
  - Mouse wheel scrolling & clickable tabs
  - Live refresh rate adjustment (`+` / `-`) and pause/resume (`Space`)

## Quick Start

```bash
# Fetch Go dependencies
go mod tidy

# Build and run
make run

# Or run with a custom refresh interval
./bin/sysmon --interval 500ms
```

## Keybindings

| Key | Action |
|---|---|
| `↑` / `↓` / Mouse Wheel | Navigate rows |
| `Tab` / `1` / `2` / Click | Switch between Processes and Sockets |
| `/` | Live filter (Esc to clear) |
| `c` / `m` / `p` / `n` | Sort by CPU / Memory / PID / Name |
| `Enter` | Open process detail modal |
| `k` | Send `SIGTERM` (with confirmation) |
| `Space` | Pause / Resume updates |
| `+` / `-` | Decrease / Increase refresh interval |
| `q` / `Ctrl+C` | Quit |

## Testing

```bash
make test
```
