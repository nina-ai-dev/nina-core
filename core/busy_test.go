package core

import (
	"errors"
	"testing"
	"time"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"
)

// A question that finds her director busy is asked again, and not for ever.
func TestABusyDirectorIsAskedAgain(t *testing.T) {
	oldWait, oldPause := busyWait, busyPause
	busyWait, busyPause = 200*time.Millisecond, 10*time.Millisecond
	defer func() { busyWait, busyPause = oldWait, oldPause }()
	k := &Core{}
	n := 0
	k.whenFree(func() error { // busy twice, then free
		if n++; n < 3 {
			return ontolink.ErrDirectorBusy
		}
		return nil
	})
	if n != 3 {
		t.Errorf("busy twice, then free: asked %d times", n)
	}
	n = 0
	k.whenFree(func() error { n++; return errors.New("the director failed") }) // another error is no reason to ask again
	if n != 1 {
		t.Errorf("a failure: asked %d times", n)
	}
	n = 0
	began := time.Now()
	k.whenFree(func() error { n++; return ontolink.ErrDirectorBusy }) // busy for good: given up after the wait
	if d := time.Since(began); n < 5 || d < busyWait || d > 5*busyWait {
		t.Errorf("busy for good: asked %d times in %v", n, d)
	}
}
