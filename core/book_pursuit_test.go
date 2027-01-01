package core

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	nlog "github.com/nina-ai-dev/nina-core/log"
	"github.com/nina-ai-dev/nina-core/tasks"
	"github.com/sky-valley/pi/ai/providers"
)

// A delegated inspection reports one symptom. Her rules open a second,
// read-only task. Each probe reports through consider as the search,
// so a model that merely says it learned something makes no progress.
func TestBookThreeCauses(t *testing.T) {
	was := rigEscalate
	rigEscalate = true
	defer func() { rigEscalate = was }()
	for _, cooking := range []bool{false, true} {
		name := "exhausted"
		if cooking {
			name = "explained"
		}
		t.Run(name, func(t *testing.T) {
			if !cooking {
				t.Skip("OPEN: with every cause ruled out, the question stays open")
			}
			r := newRig(t, tasks.All)
			consider, ok := r.k.ConsiderTool()
			if !ok || r.k.gate == nil || !r.k.knows("pursue(") {
				t.Skip("needs the ontology and pursuits")
			}
			steps := []providers.FauxResponseStep{call("inspect_air", map[string]any{})}
			var reads [3]atomic.Int32
			resume := make(chan string, 1)
			r.k.Tasks.AddTool(tasks.Tool{Name: "inspect_air", Description: "Check the air.", Bound: true,
				Parameters: map[string]any{"type": "object", "properties": map[string]any{}},
				Call: func(ctx context.Context, _ map[string]any) (string, string) {
					if st, msg := consider.Call(ctx, map[string]any{"what": "is", "quality": "humidity", "level": "high"}); st != "done" {
						return st, msg
					}
					select {
					case result := <-resume:
						return "ok", result
					case <-ctx.Done():
						return "failed", "interrupted"
					}
				}})
			for i, probe := range []string{"outside", "beside", "cooking"} {
				args := map[string]any{"what": "is", "quality": "humidity", "where": probe, "level": "low"}
				if probe == "cooking" {
					args = map[string]any{"what": "over", "occurrence": "cooking"}
					if cooking {
						args["what"] = "going"
					}
				}
				r.k.Tasks.AddTool(tasks.Tool{Name: probe, Description: "Check one possible source of damp.", Bound: true, Once: true,
					Parameters: map[string]any{"type": "object", "properties": map[string]any{}},
					Call: func(ctx context.Context, _ map[string]any) (string, string) {
						reads[i].Add(1)
						st, s := consider.Call(ctx, args)
						if st != "done" {
							t.Errorf("%s %s", st, s)
						}
						return st, s
					}})
				steps = append(steps, call(probe, map[string]any{}))
				if i == 0 {
					steps = append(steps, call(probe, map[string]any{}))
				} // an attempted repeat must use the prior answer
			}
			answer := "No source left to check."
			if cooking {
				answer = "Cooking explains it."
			}
			// Both the search and the outer task can be asked to account for their answer.
			for range 4 {
				steps = append(steps, providers.FauxStatic(say(answer)))
			}
			r.faux.SetResponses(steps)
			if o := r.k.Call(context.Background(), "home_escalate", map[string]any{"intent": "ESCALATE", "goal": "Investigate the humidity."}); o.Status != "done" {
				t.Fatalf("escalation: %v", o)
			}
			var log []string
			var seq int64
			for until := time.Now().Add(15 * time.Second); time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
				err := r.k.Log.Read(context.Background(), seq, func(e nlog.Event) error {
					seq = e.Seq
					var row struct{ Name, How, Gain, Verdict, Result string }
					json.Unmarshal(e.Data, &row)
					switch e.Stream + "/" + e.Kind {
					case "task/tool":
						log = append(log, row.Name)
					case "ontology/round":
						log = append(log, row.Gain+"/"+row.Verdict)
					case "ontology/pursuit":
						log = append(log, row.How)
					case "ontology/searched":
						log = append(log, row.Result)
					}
					return nil
				}, "ontology", "task")
				if err != nil {
					t.Fatal(err)
				}
				if len(log) > 0 && log[len(log)-1] == answer {
					break
				}
			}
			t.Log(log)
			trace := strings.Join(log, " ")
			if len(log) > 0 {
				resume <- log[len(log)-1]
			} else {
				resume <- "no report"
			}
			waitHeard(t, r.v, answer)
			for i := range reads {
				if reads[i].Load() != 1 {
					t.Errorf("probe %d reached its port %d times", i, reads[i].Load())
				}
			}
			if !strings.Contains(trace, answer) || !strings.Contains(trace, "taken up") || !strings.Contains(trace, "learned/") {
				t.Errorf("search did not report progress: %v", log)
			}
			if p, open := r.k.pursuitOf("question", "humidity"); open {
				t.Errorf("finished with no probes left and a standing question: %+v", p)
			}
			if strings.Contains(trace, "satisfied") != cooking {
				t.Errorf("wrong cause verdict: %v", log)
			}
		})
	}
}
