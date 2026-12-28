// Package service implements application operations without HTTP dependencies.
package service

import (
	"errors"

	"adv/pkg/proxypool"
)

var ErrProxyNotFound = errors.New("proxy not found")

type ProxyService struct {
	pool *proxypool.Pool
}

func NewProxyService(pool *proxypool.Pool) *ProxyService {
	return &ProxyService{pool: pool}
}

func (s *ProxyService) List() []proxypool.Status {
	return s.pool.List()
}

func (s *ProxyService) Add(address string) error {
	return s.pool.Add(address)
}

func (s *ProxyService) Remove(id uint64) error {
	if !s.pool.RemoveID(id) {
		return ErrProxyNotFound
	}
	return nil
}
