// Package scope manages the VISA connection to a Rigol oscilloscope and provides
// high-level SCPI operation functions.
package scope

import (
	"fmt"
	"sync"
	"time"

	"github.com/atotto/rigol-scope-mcp/internal/driver"
	"github.com/atotto/rigol-scope-mcp/internal/scpi"
)

const (
	minInterval         = 100 * time.Millisecond
	retryBackoff        = 500 * time.Millisecond
	maxAttempts         = 3
	postScreenshotDelay = 2 * time.Second
)

// Scope serialises all SCPI operations and caches the TCP connection and dialect
// driver. Read operations may be retried; state-changing operations must use
// CallOnce because their completion is uncertain after a communication failure.
type Scope struct {
	mu         sync.Mutex
	client     *scpi.Client
	drv        driver.ScopeDriver
	ip         string
	lastCallAt time.Time
	caps       map[driver.Capability]bool
}

// New returns a Scope targeting the oscilloscope at ip.
func New(ip string) *Scope {
	return &Scope{ip: ip}
}

// ConnectionInfo returns diagnostic details about the current connection state.
// It performs no I/O and never returns an error.
func (s *Scope) ConnectionInfo() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	info := map[string]string{
		"transport":  "LAN",
		"RIGOL_IP":   s.ip,
		"lan_target": fmt.Sprintf("TCPIP0::%s::5555::SOCKET", s.ip),
	}
	if s.client != nil {
		info["session"] = "cached/open"
		drvName := "(not detected yet)"
		if s.drv != nil {
			drvName = s.drv.Name()
		}
		info["driver"] = drvName
	} else {
		info["session"] = "not yet opened"
	}
	return info
}

// Call executes fn(client, driver) under the scope lock, enforcing a minimum
// 100 ms inter-command gap and retrying up to maxAttempts times on retryable errors.
func (s *Scope) Call(fn func(*scpi.Client, driver.ScopeDriver) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.callLocked(fn)
}

// CallOnce executes a state-changing operation exactly once. A communication
// failure invalidates the connection but never replays a possibly-applied command.
func (s *Scope) CallOnce(fn func(*scpi.Client, driver.ScopeDriver) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if wait := minInterval - time.Since(s.lastCallAt); wait > 0 {
		time.Sleep(wait)
	}
	if err := s.ensureConnected(); err != nil {
		return err
	}
	if err := fn(s.client, s.drv); err != nil {
		if scpi.IsRetryable(err) {
			s.invalidate()
			return fmt.Errorf("%w; command was not retried and instrument state may be partially applied", err)
		}
		return err
	}
	s.lastCallAt = time.Now()
	return nil
}

// Capability reports whether the connected instrument supports cap, caching the
// result for the Scope's lifetime. Detection may issue SCPI option queries, so it
// runs under the scope lock with the read-retry policy.
func (s *Scope) Capability(cap driver.Capability) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v, ok := s.caps[cap]; ok {
		return v, nil
	}
	var result bool
	err := s.callLocked(s.withDriver(func(c *scpi.Client, d driver.ScopeDriver) error {
		v, err := d.HasCapability(c, cap)
		if err != nil {
			return err
		}
		result = v
		return nil
	}))
	if err != nil {
		return false, err
	}
	if s.caps == nil {
		s.caps = make(map[driver.Capability]bool)
	}
	s.caps[cap] = result
	return result, nil
}

func (s *Scope) callLocked(fn func(*scpi.Client, driver.ScopeDriver) error) error {
	if wait := minInterval - time.Since(s.lastCallAt); wait > 0 {
		time.Sleep(wait)
	}
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if err := s.ensureConnected(); err != nil {
			return err
		}
		err := fn(s.client, s.drv)
		if err == nil {
			s.lastCallAt = time.Now()
			return nil
		}
		// Always invalidate on any error: a partial or misframed response
		// leaves the bufio.Reader in an inconsistent state, so the connection
		// must never be reused after a failure.
		lastErr = err
		s.invalidate()
		if !scpi.IsRetryable(err) {
			return err
		}
		if attempt < maxAttempts {
			// Escalate the backoff: the scope's port 5555 accepts a single
			// session and is slow to release it after a command stalls, so an
			// immediate reconnect tends to time out again. Wait longer each try.
			time.Sleep(retryBackoff * time.Duration(attempt))
		}
	}
	return lastErr
}

// CallScreenshot is like Call but advances the lastCallAt by postScreenshotDelay
// afterwards so subsequent commands wait for the scope to recover.
func (s *Scope) CallScreenshot(fn func(*scpi.Client, driver.ScopeDriver) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.callLocked(fn); err != nil {
		return err
	}
	// Advance the cooldown so the next _call waits for scope recovery.
	s.lastCallAt = time.Now().Add(postScreenshotDelay)
	return nil
}

// ensureConnected opens a new connection if one is not already cached.
func (s *Scope) ensureConnected() error {
	if s.client != nil {
		return nil
	}
	c, err := scpi.Dial(s.ip)
	if err != nil {
		return err
	}
	// Flush stale data and clear the SCPI error queue.
	_ = c.Write("*CLS")
	s.client = c
	return nil
}

// invalidate closes and discards the cached connection.
func (s *Scope) invalidate() {
	if s.client != nil {
		_ = s.client.Close()
		s.client = nil
	}
	s.drv = nil
}

// getDriver returns the cached driver, querying *IDN? if not yet known.
func getDriver(c *scpi.Client, drv *driver.ScopeDriver) (driver.ScopeDriver, error) {
	if *drv != nil {
		return *drv, nil
	}
	idn, err := c.Query("*IDN?")
	if err != nil {
		return nil, err
	}
	d, err := driver.DriverFor(idn)
	if err != nil {
		return nil, err
	}
	*drv = d
	return d, nil
}

// withDriver is a helper that ensures the driver is resolved before calling fn.
func (s *Scope) withDriver(fn func(*scpi.Client, driver.ScopeDriver) error) func(*scpi.Client, driver.ScopeDriver) error {
	return func(c *scpi.Client, _ driver.ScopeDriver) error {
		d, err := getDriver(c, &s.drv)
		if err != nil {
			return err
		}
		return fn(c, d)
	}
}
