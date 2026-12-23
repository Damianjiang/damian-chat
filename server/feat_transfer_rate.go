package main

import (
	"io"
	"sync"
	"time"
)

type transferBucket struct {
	mu       sync.Mutex
	rate     int64
	cap      int64
	tokens   int64
	at       time.Time
	lastUsed time.Time
}

func (b *transferBucket) take(n int64) {
	if n <= 0 || b.rate <= 0 {
		return
	}
	for n > 0 {
		want := n
		if want > b.cap {
			want = b.cap
		}
		for {
			b.mu.Lock()
			now := time.Now()
			if b.at.IsZero() {
				b.at = now
				b.tokens = b.cap
			}
			elapsed := now.Sub(b.at).Seconds()
			if elapsed > 0 {
				b.tokens += int64(elapsed * float64(b.rate))
				if b.tokens > b.cap {
					b.tokens = b.cap
				}
				b.at = now
			}
			if b.tokens >= want {
				b.tokens -= want
				b.mu.Unlock()
				break
			}
			wait := float64(want-b.tokens) / float64(b.rate)
			b.mu.Unlock()
			d := time.Duration(wait * float64(time.Second))
			if d < time.Millisecond {
				d = time.Millisecond
			}
			time.Sleep(d)
		}
		n -= want
	}
}

var transferBuckets = struct {
	sync.Mutex
	m map[string]*transferBucket
}{m: map[string]*transferBucket{}}

func transferBucketFor(scope, key string, rate int64) *transferBucket {
	if key == "" {
		key = "anon"
	}
	id := scope + "|" + key
	now := time.Now()
	transferBuckets.Lock()
	defer transferBuckets.Unlock()
	if b, ok := transferBuckets.m[id]; ok {
		if b.rate == rate {
			b.lastUsed = now
			return b
		}
	}
	b := &transferBucket{rate: rate, cap: rate, tokens: rate, at: now, lastUsed: now}
	transferBuckets.m[id] = b
	for k, v := range transferBuckets.m {
		if now.Sub(v.lastUsed) > 5*time.Minute {
			delete(transferBuckets.m, k)
		}
	}
	return b
}

type rateReader struct {
	base   io.Reader
	bucket *transferBucket
}

func (r *rateReader) Read(p []byte) (int, error) {
	n, err := r.base.Read(p)
	r.bucket.take(int64(n))
	return n, err
}

type rateReadSeeker struct {
	*rateReader
	seeker io.Seeker
}

func (r *rateReadSeeker) Seek(offset int64, whence int) (int64, error) {
	return r.seeker.Seek(offset, whence)
}
