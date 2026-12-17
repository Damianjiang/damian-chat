//go:build windows

package main

import (
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel32Mod          = syscall.NewLazyDLL("kernel32.dll")
	procGlobalMemoryEx   = kernel32Mod.NewProc("GlobalMemoryStatusEx")
	procGetSystemTimes   = kernel32Mod.NewProc("GetSystemTimes")
	procGetDiskFreeSpace = kernel32Mod.NewProc("GetDiskFreeSpaceExW")
)

type winMemoryStatusEx struct {
	dwLength                uint32
	dwMemoryLoad            uint32
	ullTotalPhys            uint64
	ullAvailPhys            uint64
	ullTotalPageFile        uint64
	ullAvailPageFile        uint64
	ullTotalVirtual         uint64
	ullAvailVirtual         uint64
	ullAvailExtendedVirtual uint64
}

func sysMemInfoMB() (totalMB, usedMB uint64) {
	var m winMemoryStatusEx
	m.dwLength = uint32(unsafe.Sizeof(m))
	r, _, _ := procGlobalMemoryEx.Call(uintptr(unsafe.Pointer(&m)))
	if r == 0 || m.ullTotalPhys == 0 {
		return 0, 0
	}
	totalMB = m.ullTotalPhys / 1024 / 1024
	usedMB = (m.ullTotalPhys - m.ullAvailPhys) / 1024 / 1024
	return
}

type winFiletime struct {
	Low  uint32
	High uint32
}

func winFT(f winFiletime) uint64 { return uint64(f.High)<<32 | uint64(f.Low) }

var (
	winCPUmu       sync.Mutex
	winCPUPrevIdle uint64
	winCPUPrevKern uint64
	winCPUPrevUser uint64
	winCPUPrevAt   time.Time
	winCPUPercent  float64
)

func sysCPUPercent() float64 {
	var idle, kernel, user winFiletime
	r, _, _ := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&idle)),
		uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user)),
	)
	if r == 0 {
		return 0
	}
	i, k, u := winFT(idle), winFT(kernel), winFT(user)

	winCPUmu.Lock()
	defer winCPUmu.Unlock()
	if !winCPUPrevAt.IsZero() && time.Since(winCPUPrevAt) >= 150*time.Millisecond {
		dIdle := i - winCPUPrevIdle
		dKern := k - winCPUPrevKern
		dUser := u - winCPUPrevUser
		total := dKern + dUser
		if total > 0 && total >= dIdle {
			p := float64(total-dIdle) * 100 / float64(total)
			if p < 0 {
				p = 0
			}
			if p > 100 {
				p = 100
			}
			winCPUPercent = p
		}
	}
	winCPUPrevIdle, winCPUPrevKern, winCPUPrevUser, winCPUPrevAt = i, k, u, time.Now()
	return winCPUPercent
}

func sysDiskFreeMB(path string) (totalMB, freeMB uint64) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0
	}
	var freeAvail, total, totalFree uint64
	r, _, _ := procGetDiskFreeSpace.Call(
		uintptr(unsafe.Pointer(p)),
		uintptr(unsafe.Pointer(&freeAvail)),
		uintptr(unsafe.Pointer(&total)),
		uintptr(unsafe.Pointer(&totalFree)),
	)
	if r == 0 || total == 0 {
		return 0, 0
	}
	return total / 1024 / 1024, freeAvail / 1024 / 1024
}
