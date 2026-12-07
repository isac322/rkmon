package ui

import "testing"

func TestRenderBar(t *testing.T) {
	styles := NewStyles(true)
	cases := []struct {
		name  string
		pct   float64
		width int
		want  string
	}{
		{name: "zero width", pct: 50, width: 0, want: ""},
		{name: "empty bar", pct: 0, width: 3, want: "───"},
		{name: "one-eighth block", pct: 12.5, width: 1, want: "▏"},
		{name: "half-filled bar", pct: 50, width: 3, want: "█▌─"},
		{name: "full bar", pct: 100, width: 3, want: "███"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := renderBar(styles, tc.pct, tc.width); got != tc.want {
				t.Fatalf("renderBar at %g%% with width %d = %q, want %q", tc.pct, tc.width, got, tc.want)
			}
		})
	}
}
