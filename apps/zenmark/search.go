package app

import (
	"context"
	"errors"
	"sync"

	"github.com/zenmark-org/zenmd/engine/session"
)

// searchSlot holds the cancel of the search in flight. It lives beside the Zen, keyed by it, so the app's own
// struct needs no field for it.
type searchSlot struct {
	mu     sync.Mutex
	cancel context.CancelFunc
}

var searchSlots sync.Map // *Zen -> *searchSlot

// beginSearch starts a search's context and cancels the one before: only the newest search runs.
func (z *Zen) beginSearch() (context.Context, context.CancelFunc) {
	v, _ := searchSlots.LoadOrStore(z, &searchSlot{})
	slot := v.(*searchSlot)
	ctx, cancel := context.WithCancel(context.Background())
	slot.mu.Lock()
	if slot.cancel != nil {
		slot.cancel()
	}
	slot.cancel = cancel
	slot.mu.Unlock()
	return ctx, cancel
}

// Search finds query in the pages of the open folder (see session.Search). A newer search cancels an older one,
// which then returns the context's error. The text searched and the matches are never logged.
func (z *Zen) Search(query string, o session.SearchOptions) (r0 session.SearchResult, err error) {
	ctx, cancel := z.beginSearch()
	defer cancel()
	defer func() {
		if !errors.Is(err, context.Canceled) { // a replaced search is not a failure
			z.logCall("Search", &err)
		}
	}()
	return z.s.Search(ctx, query, o)
}
