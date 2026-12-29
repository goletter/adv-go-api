package recovery

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	want := errors.New("task error")
	if err := Run(logger, "task panic", func() error { return want }); err != want || logs.Len() != 0 {
		t.Fatal("ordinary errors should pass through unchanged")
	}

	err := Run(logger, "task panic", func() error { panic(errors.New("private-value")) })
	if err == nil || err.Error() != "task panic" || strings.Contains(logs.String(), "private-value") {
		t.Fatalf("unexpected panic result: %v, %s", err, &logs)
	}
	if !strings.Contains(logs.String(), "recovery_test.go:") || !strings.Contains(logs.String(), "TestRun") {
		t.Fatal("missing call site")
	}
}
