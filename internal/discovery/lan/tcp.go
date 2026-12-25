package lan

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sort"
	"sync"
	"time"
)

// probePorts checks the provided TCP ports on a host using gentle bounded parallelism
// and retries once on timeouts (skipping retries on immediate RST/refused) for consistent results.
func probePorts(ctx context.Context, ip string, ports []int, timeout time.Duration) []int {
	if len(ports) == 0 {
		return nil
	}
	if timeout < 350*time.Millisecond {
		timeout = 350 * time.Millisecond
	}

	var (
		mu   sync.Mutex
		open []int
		wg   sync.WaitGroup
	)
	sem := make(chan struct{}, 4)

	for _, port := range ports {
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(p int) {
			defer wg.Done()
			defer func() { <-sem }()

			addr := fmt.Sprintf("%s:%d", ip, p)
			for attempt := 0; attempt < 2; attempt++ {
				if ctx.Err() != nil {
					return
				}
				dialer := net.Dialer{Timeout: timeout}
				conn, err := dialer.DialContext(ctx, "tcp", addr)
				if err == nil {
					_ = conn.Close()
					mu.Lock()
					open = append(open, p)
					mu.Unlock()
					return
				}
				// Only retry on timeout — immediate RST/refused means port is definitely closed.
				var ne net.Error
				if !errors.As(err, &ne) || !ne.Timeout() {
					return
				}
				if attempt == 0 {
					select {
					case <-ctx.Done():
						return
					case <-time.After(60 * time.Millisecond):
					}
				}
			}
		}(port)
	}
	wg.Wait()
	sort.Ints(open)
	return open
}

// tcpAlive returns the first port that accepts a connection (fast stealth-host fallback).
func tcpAlive(ctx context.Context, ip string, ports []int, timeout time.Duration) (alive bool, rttMs float64, firstPort int) {
	if len(ports) == 0 {
		return false, 0, 0
	}
	quick := ports
	if len(quick) > 4 {
		quick = []int{80, 443, 445, 22}
	}
	if timeout > 350*time.Millisecond {
		timeout = 350 * time.Millisecond
	}

	for _, p := range quick {
		if ctx.Err() != nil {
			return false, 0, 0
		}
		start := time.Now()
		dialer := net.Dialer{Timeout: timeout}
		conn, err := dialer.DialContext(ctx, "tcp", fmt.Sprintf("%s:%d", ip, p))
		if err == nil {
			_ = conn.Close()
			return true, float64(time.Since(start).Microseconds()) / 1000.0, p
		}
	}
	return false, 0, 0
}
