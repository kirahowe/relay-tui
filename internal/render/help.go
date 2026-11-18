package render

import (
	"strings"
)

// KeyHelp is one row of the list of keys: the keys as Bubble Tea names
// them, and what they do. package ui decides what keys do; its tests
// check these rows against it.
type KeyHelp struct {
	Keys []string
	What string
}

var keyGlyphs = map[string]string{"up": "↑", "down": "↓", "left": "←", "right": "→"}

// helpBox lists keys in a box, at width.
func helpBox(title string, rows []KeyHelp, width int) []string {
	names := make([]string, len(rows))
	w := 0
	for i, r := range rows {
		ks := make([]string, len(r.Keys))
		for j, k := range r.Keys {
			ks[j] = k
			if g, ok := keyGlyphs[k]; ok {
				ks[j] = g
			}
		}
		names[i] = strings.Join(ks, " ")
		w = max(w, Method.StringWidth(names[i]))
	}
	inner := InputWidth(width)
	var lines []string
	// A description wraps under itself when the line is too narrow, so
	// all of it shows.
	room := max(inner-w-2, 8)
	for i, r := range rows {
		parts := wrap(r.What, room)
		if len(parts) == 0 {
			parts = []string{""}
		}
		for j, part := range parts {
			lead := strings.Repeat(" ", w)
			if j == 0 {
				lead = names[i] + strings.Repeat(" ", w-Method.StringWidth(names[i]))
			}
			lines = append(lines, truncate(lead+"  "+styled(faint, part), inner))
		}
	}
	lines = append(lines, styled(faint, truncate("any key closes this", inner)))
	return box(title, lines, width)
}
