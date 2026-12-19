package main

import (
	"compress/gzip"
	"io"
	"os"
	"strings"
)

// 压缩归档上限：防止损坏/被篡改的 .gz 文件解压时耗尽内存。
const logDecompressLimit = 16 << 20

// compressLogFile 把明文日志 src 压缩为 dst（.gz），仅在压缩完整成功后删除 src。
// 使用 BestSpeed：日志轮转发生在写入路径上，优先低 CPU 占用，压缩率仍可达数倍。
func compressLogFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		_ = in.Close()
		return err
	}
	gz, err := gzip.NewWriterLevel(out, gzip.BestSpeed)
	if err != nil {
		_ = in.Close()
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	_, err = io.Copy(gz, io.LimitReader(in, logDecompressLimit))
	if err == nil {
		err = gz.Close()
	} else {
		_ = gz.Close()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	// 必须先关闭源文件句柄再删除/重命名：Windows 下打开中的文件无法删除，
	// 否则归档成功但明文日志残留，后续每次写入都会因超限反复触发压缩。
	_ = in.Close()
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Remove(src); err != nil {
		// 极端情况下无法删除旧文件时清空内容，避免它与归档重复并被继续追加。
		_ = os.Truncate(src, 0)
	}
	return nil
}

// readLogFile 兼容明文日志与 gzip 压缩归档。
func readLogFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if strings.HasSuffix(strings.ToLower(path), ".gz") {
		gz, err := gzip.NewReader(f)
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		return io.ReadAll(io.LimitReader(gz, logDecompressLimit))
	}
	return io.ReadAll(io.LimitReader(f, logDecompressLimit))
}

// readLogLines 按行切分日志内容，跳过空行；同时兼容明文与 .gz 归档。
func readLogLines(path string) []string {
	data, err := readLogFile(path)
	if err != nil {
		return nil
	}
	raw := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	out := make([]string, 0, len(raw))
	for _, line := range raw {
		if strings.TrimSpace(line) != "" {
			out = append(out, line)
		}
	}
	return out
}

// logArchivePaths 返回某日志的读取顺序（旧归档 → 新归档 → 活跃文件）。
// 同时兼容旧版本遗留的明文 .1 归档，升级后无需迁移数据。
func logArchivePaths(path string) []string {
	return []string{path + ".1.gz", path + ".1", path}
}

// logArchiveNames 判断文件名是否属于可清理的日志/归档文件。
func logArchiveNames(name string) bool {
	n := strings.ToLower(name)
	for _, suf := range []string{".jsonl", ".log", ".jsonl.1", ".log.1", ".jsonl.1.gz", ".log.1.gz"} {
		if strings.HasSuffix(n, suf) {
			return true
		}
	}
	return false
}
