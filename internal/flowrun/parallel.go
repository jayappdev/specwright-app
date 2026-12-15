package flowrun

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"

	"workflowstudio/internal/flow"
)

// itemError is the first failed item of a loop that stops on a failure.
type itemError struct {
	i   int
	msg string
}

func (e itemError) Error() string { return e.msg }

// runParallel runs items 0..count-1 with run, par at a time, and returns
// their results in item order and how many failed. Without keepGoing the
// first failure stops the items not yet started and cancels the running
// ones; its itemError is returned. A stop (ErrStopped, or a step that is
// the run's last) ends the loop after the items already running.
func runParallel(ctx context.Context, count, par int,
	run func(ctx context.Context, i int, stopped *bool) (flow.ItemResult, error),
	started func(i, n int), failedNow func(n int), redact func(string) string,
	keepGoing bool, stopped *bool) ([]flow.ItemResult, int, error) {
	ictx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make([]flow.ItemResult, count)
	ran := make([]bool, count)
	var (
		mu      sync.Mutex
		next    int
		failed  int
		first   error // the error that ends the loop
		stopAll bool
		wg      sync.WaitGroup
	)
	take := func() (int, bool) {
		mu.Lock()
		defer mu.Unlock()
		if next >= count || first != nil || stopAll || ictx.Err() != nil {
			return 0, false
		}
		i := next
		next++
		started(i, next)
		return i, true
	}
	for w := 0; w < min(par, count); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i, ok := take()
				if !ok {
					return
				}
				stop := false // each item its own: Walk sets it without a lock
				r, err := run(ictx, i, &stop)
				mu.Lock()
				switch {
				case errors.Is(err, ErrStopped):
					if first == nil {
						first = err
					}
					cancel()
				case err != nil && ictx.Err() != nil && ctx.Err() == nil && first != nil:
					// cancelled because another item failed: not this item's failure
				case err != nil:
					r.Error = redact(err.Error())
					failed++
					failedNow(failed)
					if !keepGoing && first == nil {
						first = itemError{i: i, msg: r.Error}
						cancel()
					}
				}
				if stop {
					stopAll = true
				}
				results[i], ran[i] = r, true
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if stopAll {
		*stopped = true
	}
	var out []flow.ItemResult
	for i, r := range results {
		if ran[i] {
			out = append(out, r)
		}
	}
	return out, failed, first
}

// ItemKey names the files of step id for the loop items d is running, so
// items (side by side or one after another) do not overwrite each other's
// input and output files: "id" outside loops, "id#3" for item 3, and
// "id#2.3" inside nested loops (the loops by id). The results folder keeps
// them under steps/<id>/items/<n>/ (core.stepFilesDir).
func ItemKey(id string, d flow.Data) string {
	if len(d.Loops) == 0 {
		return id
	}
	loops := slices.Sorted(maps.Keys(d.Loops))
	parts := make([]string, len(loops))
	for i, l := range loops {
		parts[i] = strconv.Itoa(d.Loops[l].Index)
	}
	return id + "#" + strings.Join(parts, ".")
}
