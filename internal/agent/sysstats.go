package agent

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"time"
)

// sysStats samples CPU, memory and network counters from /proc (Linux).
type sysStats struct {
	idle, total uint64
	rx, tx      uint64
	at          time.Time
}

func newSysStats() *sysStats {
	s := &sysStats{}
	s.idle, s.total = cpuTimes()
	s.rx, s.tx = netBytes()
	s.at = time.Now()
	return s
}

// sample returns CPU %, memory used %, and rx/tx Mbps since the last call.
func (s *sysStats) sample() (cpu, mem, rxMbps, txMbps float64) {
	idle, total := cpuTimes()
	if dt := total - s.total; dt > 0 {
		cpu = 100 * float64(dt-(idle-s.idle)) / float64(dt)
	}
	rx, tx := netBytes()
	if secs := time.Since(s.at).Seconds(); secs > 0 {
		rxMbps = float64(rx-s.rx) * 8 / 1e6 / secs
		txMbps = float64(tx-s.tx) * 8 / 1e6 / secs
	}
	s.idle, s.total, s.rx, s.tx, s.at = idle, total, rx, tx, time.Now()
	return cpu, memUsed(), rxMbps, txMbps
}

func cpuTimes() (idle, total uint64) {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, 0
	}
	line := strings.SplitN(string(data), "\n", 2)[0]
	f := strings.Fields(line)
	for i, v := range f[1:] {
		n, _ := strconv.ParseUint(v, 10, 64)
		total += n
		if i == 3 || i == 4 { // idle + iowait
			idle += n
		}
	}
	return
}

func memUsed() float64 {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0
	}
	defer f.Close()
	var total, avail float64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fl := strings.Fields(sc.Text())
		if len(fl) < 2 {
			continue
		}
		v, _ := strconv.ParseFloat(fl[1], 64)
		switch fl[0] {
		case "MemTotal:":
			total = v
		case "MemAvailable:":
			avail = v
		}
	}
	if total == 0 {
		return 0
	}
	return 100 * (total - avail) / total
}

func netBytes() (rx, tx uint64) {
	f, err := os.Open("/proc/net/dev")
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		i := strings.Index(line, ":")
		if i < 0 {
			continue
		}
		if name := strings.TrimSpace(line[:i]); name == "lo" {
			continue
		}
		fl := strings.Fields(line[i+1:])
		if len(fl) < 9 {
			continue
		}
		r, _ := strconv.ParseUint(fl[0], 10, 64)
		t, _ := strconv.ParseUint(fl[8], 10, 64)
		rx += r
		tx += t
	}
	return
}
