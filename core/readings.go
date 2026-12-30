package core

import (
	"slices"
	"sort"
)

// A host's readings beside the levels (Config.HostReadings; s-c1be9513 step C, B.2): what the car's world says of
// itself besides a quality's level (level_by, unread, going_on, at, still, road, suspected), given with each question
// after what was said is laid over what is read (loopWorld). What they say must agree with what stands (revisor):
//   - level_by: where a person's word replaced a sensor's fair, unknown or missing level, its origin is reported,
//     never the sensor's sensed (sensed ranks over reported: where the two agree, it is sensed); a level_by with no
//     level standing is dropped;
//   - unread: none for a quality a person's word stands for;
//   - at: where the host reads still(C,S), an at(C,S) her rules hold as begun is dropped (the sensor wins: she began
//     the defroster, and a hand switched it off);
//   - suspected: none where at, going_on or still of it stands (it is known, either way).
// Nil: the question's readings are as they were.

// hostReadings: the question's readings WORLD (after loopWorld) with the host's laid beside them.
func (k *Core) hostReadings(world []string) []string {
	if k.Cfg.HostReadings == nil {
		return world
	}
	host := k.Cfg.HostReadings()
	stands := map[string]string{} // "quality,sphere" → the level that stands in this question
	for _, a := range world {
		if n, x := atomOf(a); n == "level_is" && len(x) == 3 {
			stands[x[0]+","+x[1]] = x[2]
		}
	}
	read := k.levels()            // the sensors' levels, before any word
	reported := map[string]bool{} // the levels a person's word put in place of a sensor's fair, unknown or missing one
	for key, l := range stands {
		if r := read[key]; r != l && (r == "" || r == k.herVals().fair) {
			reported[key] = true
		}
	}
	still, known := map[string]bool{}, map[string]bool{} // "class,sphere": read as still; known to go on or not
	for _, a := range append(slices.Clone(world), host...) {
		if n, x := atomOf(a); len(x) == 2 && (n == "at" || n == "going_on" || n == "still") {
			known[x[0]+","+x[1]] = true
			if n == "still" {
				still[x[0]+","+x[1]] = true
			}
		}
	}
	for _, a := range host {
		if n, x := atomOf(a); n == "still" && len(x) == 2 {
			still[x[0]+","+x[1]] = true
		}
	}
	out := make([]string, 0, len(world)+len(host))
	for _, a := range world {
		if n, x := atomOf(a); n == "at" && len(x) == 2 && still[x[0]+","+x[1]] {
			continue // the sensor says it is not so
		}
		out = append(out, a)
	}
	var add []string
	for _, a := range host {
		n, x := atomOf(a)
		switch {
		case n == "level_by" && len(x) == 3:
			key := x[0] + "," + x[1]
			if stands[key] == "" || reported[key] {
				continue // none stands: dropped; a person's word: told below as theirs
			}
		case n == "unread" && len(x) == 3 && reported[x[0]+","+x[1]]:
			continue // the person's word is what is read of it
		case n == "suspected" && len(x) == 2 && known[x[0]+","+x[1]]:
			continue // what stands says whether it goes on
		case n == "at" && len(x) == 2 && still[x[0]+","+x[1]]:
			continue
		}
		add = append(add, a)
	}
	for key := range reported {
		add = append(add, "level_by("+key+",reported)")
	}
	sort.Strings(add)
	return append(out, slices.Compact(add)...)
}
