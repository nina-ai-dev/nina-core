package core

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/nina-ai-dev/nina-core/view"
)

// Let the older snapshot reach the renderer, but hold it before it becomes visible.
// Start the next publication there. Neither screen may end on yesterday's state.
func TestAnOlderViewCannotOvertakeItsReplacement(t *testing.T) {
	for _, card := range []bool{true, false} {
		name := "rules"
		if card {
			name = "card"
		}
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				k := &Core{Cfg: Config{Now: func() float64 { return 1 }}}
				ready, release := make(chan struct{}), make(chan struct{})
				var seen []string
				show := func(old bool) {
					if old {
						close(ready)
						<-release
						seen = append(seen, "old")
					} else {
						seen = append(seen, "new")
					}
				}
				var publish, change func()
				if card {
					k.Cfg.OnCard = func(v CardView) { show(v.State == CardOpen) }
					k.confirm.open = []*asking{{Held: Held{ID: "first", What: "share the draft"}, at: 1}}
					publish = k.publishViews
					change = func() {
						k.markCard(ConfirmCard+"first", "first", CardAnswered, ConfirmNo, BySaid)
						k.confirm.mu.Lock()
						k.confirm.open = nil
						k.confirm.mu.Unlock()
					}
				} else {
					k.View = &view.Port{Log: func(l view.Line, _, _ string) { show(strings.Contains(l.Text, "why the temperature")) }}
					k.loop.asks = map[string]float64{"why(temperature,low)": 100}
					publish = k.loopShow
					change = func() {
						k.loop.mu.Lock()
						delete(k.loop.asks, "why(temperature,low)")
						k.loop.mu.Unlock()
					}
				}
				go publish()
				<-ready
				change()
				go publish()
				synctest.Wait()
				close(release)
				synctest.Wait()
				if !slices.Equal(seen, []string{"old", "new"}) {
					t.Fatalf("render order %v", seen)
				}
			})
		})
	}
}
