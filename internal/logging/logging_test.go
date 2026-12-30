package logging

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestDailyJSONLines(t *testing.T) {
	for _, format := range []string{"json", "text"} {
		t.Run(format, func(t *testing.T) {
			var console bytes.Buffer
			dir := t.TempDir()
			logs, err := New(Config{Format: format, Dir: dir}, &console)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "adv-api-"+logs.file.day+".jsonl")
			logger := logs.With("env", "dev")
			logger.Debug("filtered")
			logger.Info("http request", "input", map[string]string{"code": "001"}, "status", 200)
			logger.Error("first line\nsecond line")
			if err := logs.Close(); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
			if len(lines) != 2 {
				t.Fatalf("expected two log records: %s", data)
			}
			var first struct {
				Env    string
				Input  map[string]string
				Status int
			}
			if err := json.Unmarshal(lines[0], &first); err != nil || first.Env != "dev" ||
				first.Input["code"] != "001" || first.Status != 200 {
				t.Fatalf("unexpected JSON fields: %s", lines[0])
			}
			var second struct{ Msg string }
			if err := json.Unmarshal(lines[1], &second); err != nil || second.Msg != "first line\nsecond line" {
				t.Fatalf("invalid multiline message: %s", lines[1])
			}
			if format == "json" && !bytes.Equal(console.Bytes(), data) {
				t.Fatal("console and file JSON differ")
			}
			if format == "text" && !bytes.Contains(console.Bytes(), []byte("level=INFO")) {
				t.Fatal("expected text on console")
			}
		})
	}
}
