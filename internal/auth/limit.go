package auth

import (
	"log/slog"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
)

// Limiter allows a number of tries per key in a period. It forgets everything on restart.
type Limiter struct {
	max    int
	period time.Duration
	now    func() time.Time

	mu        sync.Mutex
	tries     map[string][]time.Time
	lastClear time.Time
}

// NewLimiter allows max tries per key in each period.
func NewLimiter(max int, period time.Duration) *Limiter {
	return &Limiter{max: max, period: period, now: time.Now, tries: map[string][]time.Time{}}
}

// Take uses up one try. It returns false when none are left. Taking the try before checking a
// secret keeps parallel requests from getting extra ones.
func (l *Limiter) Take(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.lastClear) > l.period {
		for k, tries := range l.tries {
			if now.Sub(tries[len(tries)-1]) > l.period {
				delete(l.tries, k)
			}
		}
		l.lastClear = now
	}
	tries := slices.DeleteFunc(l.tries[key], func(t time.Time) bool { return now.Sub(t) > l.period })
	if len(tries) >= l.max {
		l.tries[key] = tries
		return false
	}
	l.tries[key] = append(tries, now)
	return true
}

// GiveBack returns the last try, because it was not a wrong one.
func (l *Limiter) GiveBack(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if n := len(l.tries[key]); n > 1 {
		l.tries[key] = l.tries[key][:n-1]
	} else {
		delete(l.tries, key)
	}
}

var warnProxy sync.Once

// Visitor identifies who sent the request: an IPv4 address, or the /64 network of an IPv6 one.
// The X-Forwarded-For header counts only when a trusted proxy sent it.
func Visitor(r *http.Request, proxies []netip.Prefix) string {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return "unknown"
	}
	addr := peer.Addr().Unmap().WithZone("")
	trusted := func(a netip.Addr) bool {
		return slices.ContainsFunc(proxies, func(p netip.Prefix) bool { return p.Contains(a) })
	}
	forwarded := strings.Join(r.Header.Values("X-Forwarded-For"), ",")
	if forwarded != "" && !trusted(addr) {
		warnProxy.Do(func() {
			slog.Warn("a proxy that is not in TRUST_PROXY sent a visitor address; all its visitors count as one",
				"proxy", addr)
		})
	}
	// The nearest proxy adds to the end, so the first untrusted address from the end is the visitor.
	hops := strings.Split(forwarded, ",")
	for i := len(hops) - 1; i >= 0 && trusted(addr); i-- {
		hop, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		addr = hop.Unmap().WithZone("")
	}
	if addr.Is6() {
		p, _ := addr.Prefix(64)
		return p.String()
	}
	return addr.String()
}

// Network is the /48 that an IPv6 visitor belongs to, which one customer often has for themselves.
// An IPv4 address stays as it is.
func Network(visitor string) string {
	p, err := netip.ParsePrefix(visitor)
	if err != nil {
		return visitor
	}
	return netip.PrefixFrom(p.Addr(), 48).Masked().String()
}
