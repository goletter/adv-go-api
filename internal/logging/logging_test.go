package logging

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestConsole(t *testing.T) {
	var console bytes.Buffer
	logs, err := New(Config{Level: "WARN", Format: "text"}, &console)
	if err != nil {
		t.Fatal(err)
	}
	logs.Info("filtered")
	logs.Warn("visible", "count", 2)
	if err := logs.Close(); err != nil {
		t.Fatal(err)
	}
	if logs.file != nil || strings.Contains(console.String(), "filtered") || !strings.Contains(console.String(), "level=WARN msg=visible count=2") {
		t.Fatalf("unexpected console output: %s", &console)
	}
	if FromContext(t.Context()) != slog.Default() {
		t.Fatal("missing process logger fallback")
	}
}

func TestDailyFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	var console bytes.Buffer
	logs, err := New(Config{Dir: dir}, &console)
	if err != nil {
		t.Fatal(err)
	}
	defer logs.Close()
	now := time.Date(2025, 2, 1, 23, 59, 59, 0, time.Local)
	logs.file.now = func() time.Time { return now }
	logs.Debug("filtered")
	logs.Info("before")
	now = now.Add(time.Second)
	logs.Info("after")
	if err := logs.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := logs.file.Write([]byte("closed")); err != os.ErrClosed {
		t.Fatalf("write after close: %v", err)
	}
	var files bytes.Buffer
	for _, day := range []struct{ date, want string }{
		{"2025-02-01", "before"},
		{"2025-02-02", "after"},
	} {
		path := filepath.Join(dir, "adv-api-"+day.date+".log")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var record struct{ Level, Msg string }
		if err := json.Unmarshal(data, &record); err != nil || record.Level != "INFO" || record.Msg != day.want {
			t.Fatalf("unexpected record: %s, %v", data, err)
		}
		files.Write(data)
	}
	if files.String() != console.String() {
		t.Fatalf("file and console differ: %s / %s", &files, &console)
	}
}

func TestFileFailureAndRecovery(t *testing.T) {
	dir := t.TempDir()
	badDir := filepath.Join(dir, "not-a-directory")
	if err := os.WriteFile(badDir, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(Config{Dir: badDir}, io.Discard); err == nil {
		t.Fatal("unusable directory accepted")
	}
	var console bytes.Buffer
	logs, err := New(Config{Dir: dir}, &console)
	if err != nil {
		t.Fatal(err)
	}
	defer logs.Close()
	next := time.Now().AddDate(0, 0, 1)
	logs.file.now = func() time.Time { return next }
	path := filepath.Join(dir, "adv-api-"+next.Format(time.DateOnly)+".log")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	logs.Info("first")
	logs.Info("second")
	if strings.Count(console.String(), `"level":"ERROR"`) != 1 || strings.Count(console.String(), `"level":"INFO"`) != 2 {
		t.Fatalf("unexpected fallback: %s", &console)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	logs.Info("recovered")
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(data, []byte("recovered")) {
		t.Fatalf("file logging did not resume: %s, %v", data, err)
	}
}

func TestConcurrentAppend(t *testing.T) {
	dir := t.TempDir()
	for range 2 {
		logs, err := New(Config{Dir: dir, Level: "debug"}, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for i := range 20 {
			wg.Go(func() { logs.With("index", i).Debug("event") })
		}
		wg.Wait()
		if err := logs.Close(); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, entry := range entries {
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for line := range bytes.Lines(data) {
			if !json.Valid(line) {
				t.Fatalf("corrupt log line: %s", line)
			}
			count++
		}
	}
	if count != 40 {
		t.Fatalf("got %d records, want 40", count)
	}
}
