package ui

import "testing"

func TestRenderBarClamping(t *testing.T) {
	styles := NewStyles(true)
	const width = 4

	for _, tc := range []struct {
		name string
		pct  float64
		want string
	}{
		{name: "below_zero", pct: -25, want: "────"},
		{name: "above_one_hundred", pct: 125, want: "████"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := renderBar(styles, tc.pct, width); got != tc.want {
				t.Errorf("renderBar at %g%% = %q, want %q", tc.pct, got, tc.want)
			}
		})
	}
}
