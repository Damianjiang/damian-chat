//go:build !windows

package main

import (
	"os"
	"strconv"
	"strings"
)

// sysNetRawCounters 读取 /proc/net/dev，汇总除 lo 外的网卡累计收发字节。
func sysNetRawCounters() (rx, tx uint64, ok bool) {
	b, err := os.ReadFile("/proc/net/dev")
	if err != nil {
		return 0, 0, false
	}
	lines := strings.Split(string(b), "\n")
	found := false
	for _, line := range lines[2:] {
		colon := strings.IndexByte(line, ':')
		if colon < 0 {
			continue
		}
		name := strings.TrimSpace(line[:colon])
		if name == "" || name == "lo" {
			continue
		}
		fields := strings.Fields(line[colon+1:])
		if len(fields) < 9 {
			continue
		}
		in, errIn := strconv.ParseUint(fields[0], 10, 64)
		out, errOut := strconv.ParseUint(fields[8], 10, 64)
		if errIn == nil && errOut == nil {
			rx += in
			tx += out
			found = true
		}
	}
	return rx, tx, found
}
