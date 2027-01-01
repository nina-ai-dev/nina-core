package tasks

import (
	"context"
	"testing"

	"github.com/sky-valley/pi/ai/providers"
)

// A tool whose plugin says one wish is one call (Once) is called once in a task, whatever the model calls. CONTROL: one
// that says nothing of it (a search) is called each time, and a Once tool's call that did nothing is made again.
func TestAToolOfOneCallIsCalledOnceInATask(t *testing.T) {
	for _, c := range []struct {
		name   string
		once   bool
		first  string
		called int
	}{{"once", true, "done", 1}, {"pending", true, "pending", 1}, {"often", false, "done", 3}, {"failed", true, "error", 2}} {
		steps := []providers.FauxResponseStep{call("photo"), call("photo"), call("photo"), say("Taken.")}
		g := newLimitRig(t, "faux-once-"+c.name, 8, steps...)
		called := 0
		g.r.AddTool(Tool{Name: "photo", Description: "photo", Once: c.once, Parameters: map[string]any{"type": "object"},
			Call: func(context.Context, map[string]any) (string, string) {
				if called++; called == 1 {
					return c.first, "the first answer"
				}
				return "done", "a photo is taken"
			}})
		task := g.r.Delegate("take a photo", "important")
		<-task.Done
		if called != c.called || task.Calls != 3 {
			t.Errorf("%s: the tool was called %d times (want %d), %d calls", c.name, called, c.called, task.Calls)
		}
	}
}
