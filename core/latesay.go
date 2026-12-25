package core

import (
	"strings"
	"sync"
	"time"
)

// A WORD HER DIRECTOR OWES HER. She tells her director an occasion (somebody came in, her machine overheats, somebody
// stays and nobody speaks) and reads in its answer whether she speaks (say_now). A director busy with its beat answers
// nothing at that moment: the occasion is told to it late (ontolink Link.Flush), and what it concludes then is
// returned to nobody: her word was lost. Her core sees it only as it crosses from her director (the link's journal,
// cause "... (told late)"). In a car that is the rule and no exception: somebody sitting down is the
// seats' change, and her director is asked about that change at the same moment (nina-car, 25 December 2026: her
// greeting never came; her log had say_now(arrival) two beats later, "told late").
//
// So an occasion whose answer came empty leaves its word here for a short while, and the late conclusion says it,
// once. Short, because a word that waited is not worth saying (a greeting to somebody long seated).

// toldLate: how the link's journal ends the cause of what it told late (metis-runtime pkg/ontolink flush).
const toldLate = "(told late)"

// lateSayFor: for how long a word waits for her director's late answer.
const lateSayFor = 20 * time.Second

type lateSay struct {
	until float64
	say   func()
}

type lateSays struct {
	mu sync.Mutex
	m  map[string]lateSay
}

// oweSay: her director answered nothing to the occasion of that class; say is her word for it, should its late
// answer be say_now(class). A newer occasion of the class takes the older one's place.
func (k *Core) oweSay(class string, say func()) {
	k.owedSays.mu.Lock()
	defer k.owedSays.mu.Unlock()
	if k.owedSays.m == nil {
		k.owedSays.m = map[string]lateSay{}
	}
	k.owedSays.m[class] = lateSay{until: k.Cfg.Now() + lateSayFor.Seconds(), say: say}
}

// unoweSay: her director answered after all: the word waits no longer. → whether it was still waiting.
func (k *Core) unoweSay(class string) bool {
	k.owedSays.mu.Lock()
	defer k.owedSays.mu.Unlock()
	_, there := k.owedSays.m[class]
	delete(k.owedSays.m, class)
	return there
}

// lateSaid: what her director concluded of something told late (the link's journal): each say_now(class) with a word
// waiting for it is said, once; one that waited too long is dropped. → how many were said.
func (k *Core) lateSaid(out []string) int {
	var says []func()
	now := k.Cfg.Now()
	k.owedSays.mu.Lock()
	for _, a := range out {
		class, ok := strings.CutPrefix(a, "say_now(")
		if !ok || !strings.HasSuffix(class, ")") {
			continue
		}
		class = strings.TrimSuffix(class, ")")
		if w, there := k.owedSays.m[class]; there {
			delete(k.owedSays.m, class)
			if now <= w.until {
				says = append(says, w.say)
			}
		}
	}
	k.owedSays.mu.Unlock()
	for _, say := range says {
		say()
	}
	return len(says)
}
