package main

import (
	"net"
	"sync"
	"time"
)

type trackConn struct {
	net.Conn
	once sync.Once
	fn   func()
}

func (c *trackConn) Close() error {
	c.once.Do(func() {
		if c.fn != nil {
			c.fn()
		}
	})
	return c.Conn.Close()
}

type connLimitListener struct {
	net.Listener
	sem      chan struct{}
	mu       sync.Mutex
	perIP    map[string]int
	maxPerIP int
}

func newConnLimitListener(inner net.Listener, maxTotal, maxPerIP int) net.Listener {
	if maxTotal < 1 {
		maxTotal = 1
	}
	return &connLimitListener{
		Listener: inner,
		sem:      make(chan struct{}, maxTotal),
		perIP:    map[string]int{},
		maxPerIP: maxPerIP,
	}
}

func (l *connLimitListener) releaseSlot() {
	select {
	case <-l.sem:
	default:
	}
}

func (l *connLimitListener) releaseIP(ip string) {
	l.mu.Lock()
	if n := l.perIP[ip]; n <= 1 {
		delete(l.perIP, ip)
	} else {
		l.perIP[ip] = n - 1
	}
	l.mu.Unlock()
}

func (l *connLimitListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		select {
		case l.sem <- struct{}{}:
		default:
			_ = c.Close()
			time.Sleep(2 * time.Millisecond)
			continue
		}
		host, _, err := net.SplitHostPort(c.RemoteAddr().String())
		if err != nil {
			host = c.RemoteAddr().String()
		}
		ip := normalizeIPString(host)
		if l.maxPerIP > 0 && ip != "" && !isLoopbackIP(ip) {
			l.mu.Lock()
			cur := l.perIP[ip]
			if cur >= l.maxPerIP {
				l.mu.Unlock()
				l.releaseSlot()
				_ = c.Close()
				time.Sleep(2 * time.Millisecond)
				continue
			}
			l.perIP[ip] = cur + 1
			l.mu.Unlock()
			return &trackConn{Conn: c, fn: func() {
				l.releaseIP(ip)
				l.releaseSlot()
			}}, nil
		}
		return &trackConn{Conn: c, fn: l.releaseSlot}, nil
	}
}
