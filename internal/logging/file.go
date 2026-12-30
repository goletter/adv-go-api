package logging

import (
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type dailyFile struct {
	mu      sync.Mutex
	dir     string
	day     string
	file    *os.File
	now     func() time.Time
	console *slog.Logger
	failed  bool
}

func openDailyFile(dir string, console *slog.Logger) (*dailyFile, error) {
	w := &dailyFile{dir: dir, console: console, now: time.Now}
	if err := w.rotate(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *dailyFile) rotate() error {
	day := w.now().Format(time.DateOnly)
	if day == w.day {
		return nil
	}
	if err := os.MkdirAll(w.dir, 0700); err != nil {
		return err
	}
	path := filepath.Join(w.dir, "adv-api-"+day+".jsonl")
	next, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if w.file != nil {
		if err := w.file.Close(); err != nil {
			w.console.Error("关闭旧日志文件失败", "error", err)
		}
	}
	w.file, w.day = next, day
	return nil
}

func (w *dailyFile) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return 0, os.ErrClosed
	}
	var n int
	err := w.rotate()
	if err == nil {
		n, err = w.file.Write(p)
	}
	// slog discards write errors. Report each outage once, without recursing
	// through the file handler, and retry on the next record.
	if err != nil && !w.failed {
		w.console.Error("写入日志文件失败", "error", err)
	}
	w.failed = err != nil
	return n, err
}

func (w *dailyFile) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}
