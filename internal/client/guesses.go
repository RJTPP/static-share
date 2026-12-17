package client

import (
	"fmt"
	"time"

	"static-share/internal/auth"
	"static-share/internal/store"
)

// guesses limits wrong answers. Nobody can lock a site for everyone: after too many wrong answers on
// it, each address still gets one try, so a visitor who knows the answer always gets in.
type guesses struct {
	perVisitor *auth.Limiter
	perSite    *auth.Limiter
	// Only for a site with too many wrong answers:
	once    *auth.Limiter // the one try of each address
	network *auth.Limiter // and a few for a large IPv6 network, where more addresses cost nothing
}

func newGuesses(perVisitor, perSite int) guesses {
	const wait = 15 * time.Minute
	return guesses{
		perVisitor: auth.NewLimiter(perVisitor, wait), perSite: auth.NewLimiter(perSite, time.Hour),
		once: auth.NewLimiter(1, wait), network: auth.NewLimiter(perVisitor, wait),
	}
}

// take uses up a try. It returns false when the visitor has to wait. A right answer gives it back.
func (g *guesses) take(site *store.Site, visitor string) (giveBack func(), ok bool) {
	// Another answer, another link or a new round from the owner starts from zero.
	all := fmt.Sprintf("%s %x %d", site.ID, site.UnlockKey, site.Round)
	one := all + " " + visitor
	var taken []func()
	giveBack = func() {
		for _, back := range taken {
			back()
		}
	}
	try := func(l *auth.Limiter, key string) bool {
		if !l.Take(key) {
			giveBack()
			return false
		}
		taken = append(taken, func() { l.GiveBack(key) })
		return true
	}
	if !try(g.perSite, all) {
		if network := auth.Network(visitor); network != visitor && !try(g.network, all+" "+network) {
			return nil, false
		}
		if !try(g.once, one) {
			return nil, false
		}
	}
	return giveBack, try(g.perVisitor, one)
}
