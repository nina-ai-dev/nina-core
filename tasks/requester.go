package tasks

import (
	"context"
	"fmt"
)

type requesterKey struct{}

// WithRequester binds the person who asked before the first tool call. The
// key is local to the host. It never goes to the model, ledger or log.
func WithRequester(ctx context.Context, by string) context.Context {
	return context.WithValue(ctx, requesterKey{}, by)
}

// Target selects before comparing speakers. A rider cannot reach past the
// task before them to stop a different one. Quiet searches are not theirs.
func (r *Runner) Target(before, by string) (id string, own bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	latest := -1
	for name, t := range r.live {
		if t.requester == "" || t.withdrawn.Load() {
			continue
		}
		if name == before {
			return name, by == t.requester
		}
		var n int
		if _, err := fmt.Sscanf(name, "task%d", &n); err == nil && n > latest {
			id, own, latest = name, by == t.requester, n
		}
	}
	return
}
