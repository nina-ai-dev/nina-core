package core

import (
	"context"
	"maps"
	"slices"

	"github.com/nina-ai-dev/nina-core/dialoguegate"
)

// Unexported so even the call's JSON contains no position. A model's own
// argument cannot be this type. Only a voice call binds a task to a person.
type taskRequest struct{ by string }

func withTaskStop(params map[string]any) map[string]any {
	out := maps.Clone(params)
	props, _ := params["properties"].(map[string]any)
	fields := maps.Clone(props)
	intent, _ := props["intent"].(map[string]any)
	if intent == nil {
		return out
	}
	field := maps.Clone(intent)
	field["enum"] = []any{"ESCALATE", "STOP"}
	fields["intent"] = field
	out["properties"] = fields
	out["required"] = []any{"intent"}
	return out
}

func (k *Core) takeTaskBack(ctx context.Context, role, by string) (string, string) {
	if k.Tasks == nil || dialoguegate.Force(ctx) != dialoguegate.Request {
		return "refused", "I need a request to stop a task."
	}
	before := ""
	if e, ok := k.Pointing(); ok && e.Class == "task" {
		before = e.ID
	}
	id, own := k.Tasks.Target(before, by)
	if id == "" {
		return "refused", "There is no running task to stop."
	}
	if by == "" || !own && role != Owner {
		return "refused", "The person who asked or the driver can stop that task."
	}
	// Activity supplies the inverse deed. Agency decides it for this role.
	out, err := k.Tell("taken_back(begin,task)", "asker("+role+")")
	if err != nil || !slices.Contains(out, "go(end,task)") {
		return "refused", "I couldn't take that task back."
	}
	if !k.Tasks.StopTask(id) {
		return "refused", "That task has ended."
	}
	// Its terminal note names the goal and reports work already completed.
	return "done", "I stopped " + id + "."
}
