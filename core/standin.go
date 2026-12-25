package core

// A stand-in's temperament (persona-plugin s-76e348cd; the maintainer, 2026-12-06: a stand-in replaces Nina for a
// while). Her Settings' "Who is here today" (nina-live app/personas.go) keeps, for each persona, a temperament held in
// one of its moods or following its days; until 2026-12-25 only Nina's own temperament ran, so a stand-in's choice
// was kept and shown but nothing applied it (nina-controller's finding). Now a stand-in's moods run while it stands in,
// on a selector of its own, kept for it, so its hold comes back with it.
//
// The fence (nina-controller, 2026-12-25): a stand-in's moods never change what Nina's own look and temperament settings
// do when she is back. Her selector (k.mood) is never touched by a stand-in: her look, her weights and her moments act
// on hers alone, and a stand-in's hold is on its own selector. Nina's own hold is her look (her Settings' "look": an
// artwork pinned, or auto), one road for her, kept with her settings.

import (
	"fmt"
	"time"

	"github.com/nina-ai-dev/nina-core/persona"
)

// standingIn is a stand-in's temperament: who, from which file, its selector.
type standingIn struct {
	name, path string
	sel        *persona.Selector
}

// StandIn sets whose temperament runs: persona NAME with its temperament file PATH stands in (its selector loaded once
// and kept for it; a new file is read anew); NAME or PATH "": Nina's own again. Her next beat evaluates it.
func (k *Core) StandIn(name, path string) error {
	var s *standingIn
	if name != "" && path != "" {
		k.mu.Lock()
		s = k.standIns[name]
		k.mu.Unlock()
		if s == nil || s.path != path {
			c, err := persona.Load(path)
			if err != nil {
				return fmt.Errorf("%s's temperament: %w", name, err)
			}
			s = &standingIn{name: name, path: path, sel: &persona.Selector{C: c}}
			k.mu.Lock()
			if k.standIns == nil {
				k.standIns = map[string]*standingIn{}
			}
			k.standIns[name] = s
			k.mu.Unlock()
		}
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.standIn != s {
		k.standIn, k.moodAt, k.moodState = s, time.Time{}, persona.State{} // a new mood at her next beat, its block given
	}
	return nil
}

// moodSel is the temperament running now and who stands in ("": Nina's own).
func (k *Core) moodSel() (*persona.Selector, string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.moodSelLocked()
}

func (k *Core) moodSelLocked() (*persona.Selector, string) {
	if k.standIn != nil {
		return k.standIn.sel, k.standIn.name
	}
	return k.mood, ""
}

// HoldMood holds persona NAME's temperament in MOOD, one of its own ("" follows its days again). A stand-in's is held
// on its own selector, which StandIn loaded (one that never stood in has none: an error). Nina's (NAME "") is her look:
// that mood's artwork pinned on her Settings, or auto.
func (k *Core) HoldMood(name, mood string) error {
	if name == "" {
		if k.mood == nil {
			return fmt.Errorf("her temperament: none here")
		}
		look := "auto"
		if mood != "" {
			d, ok := k.mood.C.Moods[mood]
			if !ok {
				return fmt.Errorf("her temperament: %q is not one of her moods", mood)
			}
			look = d.Artwork
		}
		_, err := k.Action("look", look)
		return err
	}
	k.mu.Lock()
	s := k.standIns[name]
	k.mu.Unlock()
	if s == nil {
		return fmt.Errorf("%s's temperament: it has not stood in", name)
	}
	if mood == "" {
		s.sel.Override("", time.Now())
	} else {
		if _, ok := s.sel.C.Moods[mood]; !ok {
			return fmt.Errorf("%s's temperament: %q is not one of its moods", name, mood)
		}
		s.sel.Override(mood, time.Now().AddDate(100, 0, 0)) // held until let go
	}
	k.mu.Lock()
	if k.standIn == s {
		k.moodAt = time.Time{} // at her next beat
	}
	k.mu.Unlock()
	return nil
}

// HeldMood is the mood persona NAME's temperament is held in ("": it follows its days): Nina's (NAME "") is her look's
// mood, a stand-in's its own hold.
func (k *Core) HeldMood(name string) string {
	if name == "" {
		if k.mood == nil {
			return ""
		}
		k.mu.Lock()
		look := k.settings.Persona
		k.mu.Unlock()
		for m, d := range k.mood.C.Moods {
			if look != "" && d.Artwork == look { // auto is no artwork
				return m
			}
		}
		return ""
	}
	k.mu.Lock()
	s := k.standIns[name]
	k.mu.Unlock()
	if s == nil {
		return ""
	}
	return s.sel.Held(time.Now())
}
