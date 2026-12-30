package core

import (
	"slices"
	"sort"
)

// A host's readings beside the levels (Config.HostReadings; s-c1be9513 step C, B.2): what the car's world says of
// itself besides a quality's level (level_by, unread, going_on, at, still, road, suspected), given with each question
// after what was said is laid over what is read (loopWorld). Two of them speak of a level and must agree with the one
// that stands (revisor): where a person's word stands for a quality's level, its origin is `reported` (never the
// sensor's `sensed` beside it) and it is not unread; a level_by of a quality no level stands for is dropped. The
// rest go as the host gives them. Nil: none, and the question's atoms are as before.

// hostReadings: the host's readings for a question whose readings so far are world (after loopWorld).
func (k *Core) hostReadings(world []string) []string {
	if k.Cfg.HostReadings == nil {
		return nil
	}
	stands := map[string]bool{} // "quality,sphere" a level stands for in this question
	for _, a := range world {
		if n, x := atomOf(a); n == "level_is" && len(x) == 3 {
			stands[x[0]+","+x[1]] = true
		}
	}
	said, _ := k.loopStanding()
	reported := map[string]bool{} // of those, the ones a person's word stands for
	for _, a := range said {
		if n, x := atomOf(a); n == "level_is" && len(x) == 3 && slices.Contains(world, a) {
			reported[x[0]+","+x[1]] = true
		}
	}
	var out []string
	for _, a := range k.Cfg.HostReadings() {
		n, x := atomOf(a)
		switch {
		case n == "level_by" && len(x) == 3:
			key := x[0] + "," + x[1]
			if !stands[key] || reported[key] {
				continue // none stands: dropped; a person's word: told below as theirs
			}
		case n == "unread" && len(x) == 3 && reported[x[0]+","+x[1]]:
			continue // the person's word is what is read of it
		}
		out = append(out, a)
	}
	for key := range reported {
		out = append(out, "level_by("+key+",reported)")
	}
	sort.Strings(out)
	return slices.Compact(out)
}
