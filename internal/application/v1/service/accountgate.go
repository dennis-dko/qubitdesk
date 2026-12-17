package service

import (
	"context"
	"sync"
)

// accountGates lets one operation at a time through for each account, and any
// number at once for different accounts. Each use says what it keeps apart and
// why; see UserApplicationService.edits.
//
// In the process rather than in the database, as the directory run's, the
// backup's and the install's locks are: one process serves an installation.
type accountGates struct {
	gates sync.Map
}

// enter waits until the account's gate is free, or until ctx ends, and hands
// back how to free it again.
func (g *accountGates) enter(ctx context.Context, userID uint) (leave func(), err error) {
	gate, _ := g.gates.LoadOrStore(userID, make(chan struct{}, 1))
	held := gate.(chan struct{})

	select {
	case held <- struct{}{}:
		return func() { <-held }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
