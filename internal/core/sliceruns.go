package core

import "sync"

// sliceRuns is what Next slice and Run all slices keep between runs, under
// a lock of its own rather than the Hub's: the loop's count of failed
// checks in a row and the slice its last Next slice worked on, whether the
// slices set aside are being solved at the end, each work's last passing
// run of the app's commands (for Verify slice), and the conversations Next
// slice continues.
type sliceRuns struct {
	mu     sync.Mutex
	fails  int  // Run all slices: checks failed in a row
	last   int  // Run all slices: the slice its last Next slice worked on
	again  bool // Run all slices: the slices set aside are being solved at the end
	tested map[string]sliceTested
	convos *sliceConvos // sliceconvo.go
}

func newSliceRuns() *sliceRuns {
	return &sliceRuns{tested: map[string]sliceTested{}, convos: newSliceConvos()}
}

// start: Run all slices starts (again: it solves the slices set aside).
func (r *sliceRuns) start(again bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fails, r.last, r.again = 0, 0, again
}

// ran: a Next slice worked on slice n.
func (r *sliceRuns) ran(n int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.last = n
}

func (r *sliceRuns) lastRun() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.last
}

// checked counts a slice's check: failed adds one to the failures in a
// row, a pass starts again from none. It returns the failures in a row.
func (r *sliceRuns) checked(failed bool) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	if failed {
		r.fails++
	} else {
		r.fails = 0
	}
	return r.fails
}

// solveAgain: the slices set aside are solved now, from no failures.
func (r *sliceRuns) solveAgain() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.again, r.fails = true, 0
}

func (r *sliceRuns) solvingAgain() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.again
}

// passed remembers a work's passing run of the app's commands.
func (r *sliceRuns) passed(folder string, t sliceTested) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tested[folder] = t
}

func (r *sliceRuns) lastPassed(folder string) (sliceTested, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.tested[folder]
	return t, ok
}
