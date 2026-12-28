// Package logging configures the application's structured logs.
package logging

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"

	"go.opentelemetry.io/otel/trace"
)

type Config struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
	Dir    string `yaml:"dir"`
}

func (c Config) Validate() error {
	_, err := c.options()
	return err
}

func (c Config) options() (slog.HandlerOptions, error) {
	var opts slog.HandlerOptions
	switch strings.ToLower(c.Level) {
	case "debug":
		opts.Level = slog.LevelDebug
	case "", "info":
		opts.Level = slog.LevelInfo
	case "warn":
		opts.Level = slog.LevelWarn
	case "error":
		opts.Level = slog.LevelError
	default:
		return opts, errors.New("log.level 必须是 debug、info、warn 或 error")
	}
	switch strings.ToLower(c.Format) {
	case "", "json", "text":
	default:
		return opts, errors.New("log.format 必须是 json 或 text")
	}
	if c.Dir != "" && strings.TrimSpace(c.Dir) == "" {
		return opts, errors.New("log.dir 不能只包含空白字符")
	}
	return opts, nil
}

// Service owns the log file. The caller retains ownership of the console.
type Service struct {
	*slog.Logger
	file *dailyFile
}

// New always logs to console. A non-empty Dir also enables daily log files.
func New(cfg Config, console io.Writer) (*Service, error) {
	opts, err := cfg.options()
	if err != nil {
		return nil, err
	}
	handler := func(w io.Writer) slog.Handler {
		if strings.EqualFold(cfg.Format, "text") {
			return slog.NewTextHandler(w, &opts)
		}
		return slog.NewJSONHandler(w, &opts)
	}
	screen := handler(console)
	service := &Service{Logger: slog.New(screen)}
	if cfg.Dir != "" {
		file, err := openDailyFile(cfg.Dir, service.Logger)
		if err != nil {
			return nil, err
		}
		service.file = file
		service.Logger = slog.New(slog.NewMultiHandler(screen, handler(file)))
	}
	return service, nil
}

func (s *Service) Close() error {
	if s.file == nil {
		return nil
	}
	return s.file.Close()
}

type loggerKey struct{}

func WithLogger(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerKey{}, logger)
}

// FromContext returns the request logger, or the process logger outside HTTP.
func FromContext(ctx context.Context) *slog.Logger {
	logger, _ := ctx.Value(loggerKey{}).(*slog.Logger)
	if logger == nil {
		logger = slog.Default()
	}
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		return logger.With("trace_id", sc.TraceID().String(), "span_id", sc.SpanID().String())
	}
	return logger
}
