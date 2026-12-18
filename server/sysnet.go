package main

import (
	"sync"
	"time"
)

// SysNetSample 实时网络传输速率与本次运行累计流量（字节/秒、字节）。
type SysNetSample struct {
	RxBps   float64 `json:"rxBps"`
	TxBps   float64 `json:"txBps"`
	RxTotal uint64  `json:"rxTotal"`
	TxTotal uint64  `json:"txTotal"`
}

var sysNetState = struct {
	mu     sync.Mutex
	inited bool
	lastAt time.Time
	prevRx uint64
	prevTx uint64
	sample SysNetSample
}{}

// sysNetSnapshot 根据网卡累计字节数计算实时上下行速率；短时间多次调用复用上次速率。
func sysNetSnapshot() SysNetSample {
	rx, tx, ok := sysNetRawCounters()
	sysNetState.mu.Lock()
	defer sysNetState.mu.Unlock()
	if !ok {
		return sysNetState.sample
	}
	now := time.Now()
	if !sysNetState.inited {
		sysNetState.inited = true
		sysNetState.prevRx, sysNetState.prevTx = rx, tx
		sysNetState.lastAt = now
		return sysNetState.sample
	}
	dt := now.Sub(sysNetState.lastAt).Seconds()
	if dt >= 0.5 {
		var dRx, dTx uint64
		// 网卡计数器回绕/重置时按 0 处理并更新基线，避免出现巨大或负速率
		if rx >= sysNetState.prevRx {
			dRx = rx - sysNetState.prevRx
		}
		if tx >= sysNetState.prevTx {
			dTx = tx - sysNetState.prevTx
		}
		sysNetState.sample.RxBps = float64(dRx) / dt
		sysNetState.sample.TxBps = float64(dTx) / dt
		sysNetState.sample.RxTotal += dRx
		sysNetState.sample.TxTotal += dTx
		sysNetState.prevRx, sysNetState.prevTx = rx, tx
		sysNetState.lastAt = now
	}
	return sysNetState.sample
}
