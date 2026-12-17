package main

import "testing"

func TestFitSize(t *testing.T) {
	for _, c := range []struct {
		sw, sh, w, h int
		max          bool
	}{
		{1920, 1080, startWidth, startHeight, false}, // room: as it is
		{1366, 768, 1326, 672, false},                // a common laptop: shorter
		{1280, 720, 1240, 624, false},
		{1024, 768, 984, 672, false},
		{800, 600, startWidth, startHeight, true}, // too small: maximized
		{0, 0, startWidth, startHeight, false},    // unknown: as it is
	} {
		w, h, max := fitSize(c.sw, c.sh)
		if w != c.w || h != c.h || max != c.max {
			t.Errorf("fitSize(%d, %d) = %d, %d, %v; want %d, %d, %v", c.sw, c.sh, w, h, max, c.w, c.h, c.max)
		}
	}
}
