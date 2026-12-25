package core

import "time"

// HistoryStreams: the streams of her log that are a trace of what she did, and that nothing rebuilds her from: which
// rules fired and what they asked (tick, ontology, gate, reasoning), what was said and noted (dialog, view), what a
// finger touched (gesture), what her host tells of itself (sys: a plugin loaded, a tool's whole answer). Their readers
// look at the newest row of a kind, at the last few hundred rows, or back to a time; none replays them.
//
// NAMED ONE BY ONE, each read for that before it was put here. A stream that is not named is not bounded: a new one
// then grows where it can be seen, while "all but her state" would silently take the rows of a state stream that
// somebody adds later. Her state's streams (her timers, what she holds, her routines, her music, her habits' calls,
// her cognition, her settings) are replayed through her log (nlog.Replay), and her log refuses to bound them if one is
// ever named here by mistake. The world's stream bounds itself (a snapshot and a prune every hour, world.go).
var HistoryStreams = []string{"sys", "ontology", "tick", "gate", "reasoning", "dialog", "view", "gesture"}

// BoundLog bounds her log's history (nlog.Bound over HistoryStreams): the rows older than age (0: no bound by age) or
// beyond the newest most of them (0: no bound by number) are deleted. → how many. When and with what numbers is her
// host's: a machine that runs for years and has a small partition (a car) calls it at her start and once a day; a host
// that never calls it keeps everything, as before.
func (k *Core) BoundLog(age time.Duration, most int64) (int64, error) {
	if k.Log == nil {
		return 0, nil
	}
	before := 0.0
	if age > 0 {
		before = k.Cfg.Now() - age.Seconds()
	}
	return k.Log.Bound(HistoryStreams, before, most)
}
