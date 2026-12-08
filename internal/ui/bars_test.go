package ui

import "testing"

func TestRenderBarClamping(t *testing.T) {
	styles := NewStyles(true)
	const width = 3

	tests := []struct {
		name string
		pct  float64
		want string
	}{
		{name: "below_zero", pct: -25, want: "───"},
		{name: "above_one_hundred", pct: 125, want: "███"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := renderBar(styles, tt.pct, width); got != tt.want {
				t.Errorf("renderBar at %g%% with width %d = %q, want %q", tt.pct, width, got, tt.want)
			}
		})
	}
}
