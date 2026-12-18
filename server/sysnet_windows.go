//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	iphlpapiMod    = syscall.NewLazyDLL("iphlpapi.dll")
	procGetIfTable = iphlpapiMod.NewProc("GetIfTable")
)

// MIB_IFROW（Windows SDK ipifcons.h），用于 GetIfTable 读取各网卡累计收发字节。
type mibIfRow struct {
	Name            [256]uint16
	Index           uint32
	Type            uint32
	Mtu             uint32
	Speed           uint32
	PhysAddrLen     uint32
	PhysAddr        [8]byte
	AdminStatus     uint32
	OperStatus      uint32
	LastChange      uint32
	InOctets        uint32
	InUcastPkts     uint32
	InNUcastPkts    uint32
	InDiscards      uint32
	InErrors        uint32
	InUnknownProtos uint32
	OutOctets       uint32
	OutUcastPkts    uint32
	OutNUcastPkts   uint32
	OutDiscards     uint32
	OutErrors       uint32
	OutQLen         uint32
	DescrLen        uint32
	Descr           [256]byte
}

const (
	// MIB_IF_OPER_STATUS_CONNECTED = 4 / OPERATIONAL = 5；0-3 为未连接/不可达
	ifOperStatusConnectedMin = 4
	ifTypeSoftwareLoopback   = 24
)

func sysNetRawCounters() (rx, tx uint64, ok bool) {
	var size uint32
	_, _, _ = procGetIfTable.Call(0, uintptr(unsafe.Pointer(&size)), 0)
	if size == 0 {
		return 0, 0, false
	}
	buf := make([]byte, int(size)+1024)
	n := uint32(len(buf))
	ret, _, _ := procGetIfTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)), 0)
	if ret != 0 || n < 4 || n > uint32(len(buf)) {
		return 0, 0, false
	}
	rows := int(*(*uint32)(unsafe.Pointer(&buf[0])))
	if rows <= 0 {
		return 0, 0, false
	}
	rowSize := unsafe.Sizeof(mibIfRow{})
	if 4+rowSize*uintptr(rows) > uintptr(len(buf)) {
		return 0, 0, false
	}
	table := unsafe.Slice((*mibIfRow)(unsafe.Pointer(&buf[4])), rows)
	// Windows 会为同一块物理网卡额外列出 WFP/QoS/NDIS 等过滤驱动行，且计数器与基础网卡完全相同；
	// 按 (InOctets, OutOctets) 去重，避免把同一份流量重复累加。
	seen := make(map[[2]uint32]struct{}, rows)
	for i := range table {
		row := &table[i]
		if row.OperStatus < ifOperStatusConnectedMin {
			continue
		}
		if row.Type == ifTypeSoftwareLoopback {
			continue
		}
		key := [2]uint32{row.InOctets, row.OutOctets}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		rx += uint64(row.InOctets)
		tx += uint64(row.OutOctets)
	}
	return rx, tx, true
}
