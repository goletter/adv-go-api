// Package proxypool provides a concurrency-safe, round-robin HTTP proxy pool.
package proxypool

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ErrNoProxy       = errors.New("proxypool: no proxy available")
	ErrInvalidProxy  = errors.New("proxypool: invalid proxy URL")
	ErrInvalidConfig = errors.New("proxypool: negative failure threshold or cooldown")
)

// Config controls failure handling. Zero values use a threshold of 3 failures
// and a cooldown of 30 seconds. Proxies must be absolute proxy URLs.
type Config struct {
	Proxies          []string
	FailureThreshold int
	Cooldown         time.Duration
}

type entry struct {
	id       uint64
	address  url.URL
	failures int
	until    time.Time
}

// Pool must not be copied after first use. Its zero value is ready for use.
type Pool struct {
	mu        sync.Mutex
	entries   []entry
	next      int
	threshold int
	cooldown  time.Duration
	sequence  uint64
}

func New(cfg Config) (*Pool, error) {
	if cfg.FailureThreshold < 0 || cfg.Cooldown < 0 {
		return nil, ErrInvalidConfig
	}
	p := &Pool{threshold: cfg.FailureThreshold, cooldown: cfg.Cooldown}
	for _, address := range cfg.Proxies {
		if err := p.Add(address); err != nil {
			return nil, err
		}
	}
	return p, nil
}

func parse(address string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u == nil || u.Hostname() == "" || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, ErrInvalidProxy
	}
	u.Scheme = strings.ToLower(u.Scheme)
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return nil, ErrInvalidProxy
		}
	} else if strings.HasSuffix(u.Host, ":") {
		return nil, ErrInvalidProxy
	}
	switch u.Scheme {
	case "http", "https", "socks5", "socks5h":
	default:
		return nil, ErrInvalidProxy
	}
	u.Host = strings.ToLower(u.Host)
	u.Path = ""
	u.RawPath = ""
	return u, nil
}

// Add adds a proxy. Adding an existing URL is a no-op, preserving its health.
// Errors intentionally omit the URL, which may contain credentials.
func (p *Pool) Add(address string) error {
	u, err := parse(address)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, e := range p.entries {
		if e.address.String() == u.String() {
			return nil
		}
	}
	p.sequence++
	p.entries = append(p.entries, entry{id: p.sequence, address: *u})
	return nil
}

// Remove removes a proxy and reports whether it was present.
func (p *Pool) Remove(address string) bool {
	u, err := parse(address)
	if err != nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for i, e := range p.entries {
		if e.address.String() == u.String() {
			p.remove(i)
			return true
		}
	}
	return false
}

// Status is a point-in-time snapshot. URL excludes all proxy credentials.
type Status struct {
	ID            uint64    `json:"id" minimum:"1" format:"uint64" example:"1"`
	URL           string    `json:"url" format:"uri" example:"http://127.0.0.1:7890"`
	Failures      int       `json:"failures" minimum:"0" example:"0"`
	Available     bool      `json:"available" example:"true"`                                       // 表示当前是否允许参与轮询。
	CooldownUntil time.Time `json:"cooldown_until,omitzero" format:"date-time" validate:"optional"` // 仅在冷却期间返回。
}

// List returns independent snapshots in rotation order, starting at the first
// configured proxy. IDs are stable until removal and local to this Pool.
func (p *Pool) List() []Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	statuses := make([]Status, 0, len(p.entries))
	now := time.Now()
	for _, e := range p.entries {
		u := e.address
		u.User = nil
		status := Status{ID: e.id, URL: u.String(), Failures: e.failures, Available: !now.Before(e.until)}
		if now.Before(e.until) {
			status.CooldownUntil = e.until
		} else if !e.until.IsZero() {
			status.Failures = 0
		}
		statuses = append(statuses, status)
	}
	return statuses
}

// RemoveID removes a proxy using the ID returned by List. In-flight requests
// using that proxy are not canceled.
func (p *Pool) RemoveID(id uint64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i, e := range p.entries {
		if e.id == id {
			p.remove(i)
			return true
		}
	}
	return false
}

// remove requires p.mu to be held.
func (p *Pool) remove(i int) {
	copy(p.entries[i:], p.entries[i+1:])
	p.entries[len(p.entries)-1] = entry{}
	p.entries = p.entries[:len(p.entries)-1]
	if i < p.next {
		p.next--
	}
	if p.next >= len(p.entries) {
		p.next = 0
	}
}

// Len returns the number of configured proxies, including cooling proxies.
func (p *Pool) Len() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.entries)
}

// Next returns a copy of the next available proxy URL. It fails closed when
// all proxies are cooling down or the pool is empty; it never selects a direct
// connection. Expired cooldowns are recovered lazily during selection.
func (p *Pool) Next() (*url.URL, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	for range p.entries {
		e := &p.entries[p.next]
		p.next = (p.next + 1) % len(p.entries)
		if now.Before(e.until) {
			continue
		}
		if !e.until.IsZero() {
			e.failures = 0
			e.until = time.Time{}
		}
		u := e.address
		return &u, nil
	}
	return nil, ErrNoProxy
}

// Proxy can be assigned to http.Transport.Proxy. Transport does not report
// request outcomes to the pool; use Next and a fixed proxy transport when
// explicit per-proxy health reporting is required.
func (p *Pool) Proxy(_ *http.Request) (*url.URL, error) {
	return p.Next()
}

// ReportSuccess clears failures and cooldown for an existing proxy.
func (p *Pool) ReportSuccess(address string) {
	p.report(address, true)
}

// ReportFailure records a failure and starts a cooldown at the configured
// threshold. Reports for unknown proxies are ignored. Failures received during
// a cooldown do not extend it. The caller decides which errors indicate an
// unhealthy proxy; application HTTP errors need not indicate proxy failure.
func (p *Pool) ReportFailure(address string) {
	p.report(address, false)
}

func (p *Pool) report(address string, success bool) {
	u, err := parse(address)
	if err != nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.entries {
		e := &p.entries[i]
		if e.address.String() != u.String() {
			continue
		}
		if success {
			e.failures = 0
			e.until = time.Time{}
			return
		}
		now := time.Now()
		if now.Before(e.until) {
			return
		}
		if !e.until.IsZero() {
			e.failures = 0
			e.until = time.Time{}
		}
		threshold, cooldown := p.threshold, p.cooldown
		if threshold == 0 {
			threshold = 3
		}
		if cooldown == 0 {
			cooldown = 30 * time.Second
		}
		e.failures++
		if e.failures >= threshold {
			e.until = now.Add(cooldown)
		}
		return
	}
}
