//go:build linux

package service

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var cpuSampleMu sync.Mutex
var lastCPUTotal, lastCPUIdle uint64
var lastCPUTime time.Time

// hostCPUUsage samples /proc/stat. The first call primes the counters and
// reports 0; subsequent calls (the monitor polls every few seconds) return a
// real utilisation percentage.
func hostCPUUsage() float64 {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return 0
	}
	fields := strings.Fields(sc.Text())
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0
	}
	var vals []uint64
	for _, s := range fields[1:] {
		v, _ := strconv.ParseUint(s, 10, 64)
		vals = append(vals, v)
	}
	var total, idle uint64
	for i, v := range vals {
		total += v
		if i == 3 || i == 4 { // idle + iowait
			idle += v
		}
	}
	cpuSampleMu.Lock()
	defer cpuSampleMu.Unlock()
	now := time.Now()
	if lastCPUTime.IsZero() || total <= lastCPUTotal {
		lastCPUTotal, lastCPUIdle, lastCPUTime = total, idle, now
		return 0
	}
	dTotal := total - lastCPUTotal
	dIdle := idle - lastCPUIdle
	lastCPUTotal, lastCPUIdle, lastCPUTime = total, idle, now
	if dTotal == 0 {
		return 0
	}
	usage := 100 * (1 - float64(dIdle)/float64(dTotal))
	if usage < 0 {
		usage = 0
	}
	if usage > 100 {
		usage = 100
	}
	return usage
}

func hostMemory() (usedMB, totalMB, percent float64) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, 0, 0
	}
	defer f.Close()
	var totalKB, availKB float64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		switch fields[0] {
		case "MemTotal:":
			totalKB, _ = strconv.ParseFloat(fields[1], 64)
		case "MemAvailable:":
			availKB, _ = strconv.ParseFloat(fields[1], 64)
		}
	}
	if totalKB <= 0 {
		return 0, 0, 0
	}
	totalMB = totalKB / 1024
	usedMB = (totalKB - availKB) / 1024
	percent = usedMB / totalMB * 100
	return
}

func hostDiskUsage() (usedGB, totalGB, percent float64) {
	var st syscall.Statfs_t
	if err := syscall.Statfs("/", &st); err != nil {
		return 0, 0, 0
	}
	total := float64(st.Blocks) * float64(st.Bsize)
	free := float64(st.Bfree) * float64(st.Bsize)
	if total <= 0 {
		return 0, 0, 0
	}
	used := total - free
	return used / 1024 / 1024 / 1024, total / 1024 / 1024 / 1024, used / total * 100
}
