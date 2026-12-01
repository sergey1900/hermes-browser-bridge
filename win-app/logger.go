//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type BridgeLogger struct {
	mu      sync.Mutex
	entries []string
	onLog   func()
}

var logger = &BridgeLogger{}

func logFilePath() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = appDataDir()
	}
	dir := filepath.Join(base, "HermesBrowserBridge")
	_ = os.MkdirAll(dir, 0o700)
	return filepath.Join(dir, "bridge.log")
}

func (l *BridgeLogger) Log(level, msg string) {
	clean := strings.TrimSpace(strings.ReplaceAll(msg, "\r", ""))
	if clean == "" {
		return
	}
	line := fmt.Sprintf("[%s] [%s] %s", time.Now().Format("2006-01-02 15:04:05"), level, clean)

	l.mu.Lock()
	l.entries = append(l.entries, line)
	if len(l.entries) > 400 {
		l.entries = l.entries[len(l.entries)-400:]
	}
	l.appendFile(line + "\n")
	cb := l.onLog
	l.mu.Unlock()

	if cb != nil {
		cb()
	}
}

func (l *BridgeLogger) Info(msg string)  { l.Log("INFO", msg) }
func (l *BridgeLogger) Warn(msg string)  { l.Log("WARN", msg) }
func (l *BridgeLogger) Error(msg string) { l.Log("ERROR", msg) }

func (l *BridgeLogger) Text() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.entries, "\r\n")
}

func (l *BridgeLogger) Clear() {
	l.mu.Lock()
	l.entries = nil
	_ = os.WriteFile(logFilePath(), []byte(""), 0o600)
	cb := l.onLog
	l.mu.Unlock()
	if cb != nil {
		cb()
	}
}

func (l *BridgeLogger) appendFile(line string) {
	p := logFilePath()
	if info, err := os.Stat(p); err == nil && info.Size() > 1048576 {
		_ = os.Remove(p + ".1")
		_ = os.Rename(p, p+".1")
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line)
}
