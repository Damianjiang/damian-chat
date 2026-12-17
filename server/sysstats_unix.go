//go:build !windows

package main

import (
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

func sysMemInfoMB() (totalMB, usedMB uint64) {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, 0
	}
	var totalKB, availKB uint64
	for _, line := range strings.Split(string(b), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		n, _ := strconv.ParseUint(fields[1], 10, 64)
		switch fields[0] {
		case "MemTotal:":
			totalKB = n
		case "MemAvailable:":
			availKB = n
		}
	}
	if totalKB == 0 {
		return 0, 0
	}
	totalMB = totalKB / 1024
	usedKB := uint64(0)
	if availKB < totalKB {
		usedKB = totalKB - availKB
	}
	usedMB = usedKB / 1024
	return
}

var (
	unixCPUmu       sync.Mutex
	unixCPUPrevIdle uint64
	unixCPUPrevTot  uint64
	unixCPUPrevAt   time.Time
	unixCPUPercent  float64
)

func sysCPUPercent() float64 {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0
	}
	first := strings.SplitN(string(b), "\n", 2)[0]
	fields := strings.Fields(first)
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0
	}
	var vals []uint64
	for _, f := range fields[1:] {
		n, _ := strconv.ParseUint(f, 10, 64)
		vals = append(vals, n)
	}
	idle := vals[3]
	if len(vals) > 4 {
		idle += vals[4]
	}
	var total uint64
	for _, v := range vals {
		total += v
	}
	unixCPUmu.Lock()
	defer unixCPUmu.Unlock()
	if !unixCPUPrevAt.IsZero() && time.Since(unixCPUPrevAt) >= 150*time.Millisecond && total > unixCPUPrevTot {
		dTot := total - unixCPUPrevTot
		dIdle := idle - unixCPUPrevIdle
		if dTot > 0 && dTot >= dIdle {
			p := float64(dTot-dIdle) * 100 / float64(dTot)
			if p < 0 {
				p = 0
			}
			if p > 100 {
				p = 100
			}
			unixCPUPercent = p
		}
	}
	unixCPUPrevIdle, unixCPUPrevTot, unixCPUPrevAt = idle, total, time.Now()
	return unixCPUPercent
}

func sysDiskFreeMB(path string) (totalMB, freeMB uint64) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0
	}
	total := float64(st.Blocks) * float64(st.Bsize)
	free := float64(st.Bavail) * float64(st.Bsize)
	if total <= 0 {
		return 0, 0
	}
	return uint64(total) / 1024 / 1024, uint64(free) / 1024 / 1024
}
