// Package service implements application operations without HTTP dependencies.
package service

import (
	"context"
	"errors"

	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"adv/pkg/proxypool"
)

var ErrProxyNotFound = errors.New("proxy not found")

type ProxyService struct {
	pool *proxypool.Pool
}

func NewProxyService(pool *proxypool.Pool) *ProxyService {
	return &ProxyService{pool: pool}
}

func proxySpan(ctx context.Context, name string) trace.Span {
	tracer := trace.SpanFromContext(ctx).TracerProvider().Tracer("adv/internal/service")
	_, span := tracer.Start(ctx, name)
	return span
}

func (s *ProxyService) List(ctx context.Context) []proxypool.Status {
	span := proxySpan(ctx, "proxy.list")
	defer func() { span.End() }()
	return s.pool.List()
}

func (s *ProxyService) Add(ctx context.Context, address string) error {
	span := proxySpan(ctx, "proxy.add")
	defer func() { span.End() }()
	err := s.pool.Add(address)
	if err != nil {
		span.SetStatus(codes.Error, "add proxy failed")
	}
	return err
}

func (s *ProxyService) Remove(ctx context.Context, id uint64) error {
	span := proxySpan(ctx, "proxy.remove")
	defer func() { span.End() }()
	if !s.pool.RemoveID(id) {
		span.SetStatus(codes.Error, "proxy not found")
		return ErrProxyNotFound
	}
	return nil
}
