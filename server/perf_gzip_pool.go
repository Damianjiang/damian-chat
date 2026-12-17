package main

import (
	"compress/gzip"
	"io"
	"sync"
)

var gzipWriterPool = sync.Pool{
	New: func() any {
		gw, err := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
		if err != nil {
			gw = gzip.NewWriter(io.Discard)
		}
		return gw
	},
}

func getGzipWriter(w io.Writer) *gzip.Writer {
	gw := gzipWriterPool.Get().(*gzip.Writer)
	gw.Reset(w)
	return gw
}

func putGzipWriter(gw *gzip.Writer) {
	if gw == nil {
		return
	}
	_ = gw.Close()
	gw.Reset(io.Discard)
	gzipWriterPool.Put(gw)
}
