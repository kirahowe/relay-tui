package render

import (
	"strings"
)

// Wide hub mode draws its parts as panels: a rounded frame with the
// panel's title in its top border and a count or note at the right of it.
// The panel that has the keys has its frame in the accent colour; the
// others are faint. Key hints are written key first, the key in the
// accent colour and what it does faint.

// framed is the inside width of a panel width wide: a border and a space
// on each side.
func framed(width int) int { return max(width-4, 1) }

// focusKind is how a box is drawn by what the keys do in it. The border
// carries it by shape as well as by colour, so it shows on a terminal with
// no colours, in a light or a dark theme: a quiet rounded frame when the
// keys are elsewhere, a heavy frame when they are in the box moving, and a
// double frame when they are typing in it.
type focusKind int

const (
	focusNone focusKind = iota
	focusMoving
	focusTyping
)

// frameGlyphs are the characters of a frame: its corners, and the rules
// and bars of its sides.
type frameGlyphs struct{ tl, tr, bl, br, h, v string }

func glyphsOf(k focusKind) frameGlyphs {
	switch k {
	case focusMoving:
		return frameGlyphs{"┏", "┓", "┗", "┛", "━", "┃"}
	case focusTyping:
		return frameGlyphs{"╔", "╗", "╚", "╝", "═", "║"}
	}
	return frameGlyphs{"╭", "╮", "╰", "╯", "─", "│"}
}

// panel draws lines in a frame exactly width wide and height tall. title
// and right sit in the top border, foot in the bottom one; all three are
// styled already. Lines are cut or padded to the inside width, and there
// are always height-2 of them, blank at the end. focus draws the frame in
// the accent colour; the boxes of the screen use panelAs, which also
// changes its shape.
func panel(title, right, foot string, lines []string, width, height int, focus bool) []string {
	bc := faint
	if focus {
		bc = accent
	}
	return framed2(title, right, foot, lines, width, height, bc, glyphsOf(focusNone))
}

// panelAs is panel for a box of the screen: its frame says, by colour and
// by shape, whether the keys are outside it, in it moving, or typing in it.
func panelAs(title, right, foot string, lines []string, width, height int, kind focusKind) []string {
	bc := faint
	if kind != focusNone {
		bc = accent | bold
	}
	return framed2(title, right, foot, lines, width, height, bc, glyphsOf(kind))
}

func framed2(title, right, foot string, lines []string, width, height int, bc style, g frameGlyphs) []string {
	if !boxed(width) || height < 2 {
		out := make([]string, 0, height)
		for i := 0; i < height; i++ {
			l := ""
			if i < len(lines) {
				l = truncate(lines[i], width)
			}
			out = append(out, l)
		}
		return out
	}
	inner := framed(width)
	top := styled(bc, g.tl+g.h)
	if title != "" {
		top += " " + truncate(title, max(width-6, 1)) + " "
	}
	end := styled(bc, g.tr)
	if right != "" {
		r := truncate(right, max(width-Method.StringWidth(top)-6, 0))
		if r != "" {
			end = " " + r + " " + styled(bc, g.h+g.tr)
		}
	}
	out := []string{edge(top, end, bc, g.h, width)}
	for i := 0; i < height-2; i++ {
		l := ""
		if i < len(lines) {
			l = lines[i]
		}
		l = truncate(l, inner)
		l += strings.Repeat(" ", max(inner-Method.StringWidth(l), 0))
		out = append(out, styled(bc, g.v)+" "+l+sgr(0)+" "+styled(bc, g.v))
	}
	bottom := styled(bc, g.bl)
	if foot != "" {
		bottom = styled(bc, g.bl+g.h) + " " + truncate(foot, max(width-6, 1)) + " "
	}
	return append(out, edge(bottom, styled(bc, g.br), bc, g.h, width))
}

// edge fills a border row between left and right with the rule h in
// style bc.
func edge(left, right string, bc style, h string, width int) string {
	n := width - Method.StringWidth(left) - Method.StringWidth(right)
	return left + styled(bc, strings.Repeat(h, max(n, 0))) + right
}

// barRow is a row of a panel tinted edge to edge, as a selection is: line
// padded to width, every part of it on the tint.
func barRow(line string, width int) string {
	line = truncate(line, width)
	line += strings.Repeat(" ", max(width-Method.StringWidth(line), 0))
	return tint(line, selBar)
}

// tint lays bg under every part of an already styled line.
func tint(line string, bgst style) string {
	var b strings.Builder
	cur := style(0)
	b.WriteString(sgr(bgst))
	rest := line
	for {
		loc := sgrRE.FindStringIndex(rest)
		if loc == nil {
			b.WriteString(rest)
			break
		}
		b.WriteString(rest[:loc[0]])
		cur = parseSGR(rest[loc[0]:loc[1]])
		b.WriteString(sgr(cur&^(0xff<<bgShift) | bgst))
		rest = rest[loc[1]:]
	}
	b.WriteString(sgr(0))
	return b.String()
}

// tinted says the terminal's colours are known, so tints show.
func tinted() bool {
	_, ok := tintOf(tintChip)
	return ok
}

// block lays lines on a tint edge to edge, width wide, with a tinted row
// above and below: the operator's own words in the conversation.
func block(lines []string, width int) []string {
	pad := func(l string) string {
		l = truncate(l, width)
		return tint(l+strings.Repeat(" ", max(width-Method.StringWidth(l), 0)), chipBg)
	}
	out := []string{pad("")}
	for _, l := range lines {
		out = append(out, pad(l))
	}
	return append(out, pad(""))
}

// styleKeys styles a hint written "key what · key what": each key in the
// accent colour, what it does faint, and a faint • between them. A part
// with no space in it is all key.
func styleKeys(hint string) string {
	var parts []string
	for _, p := range strings.Split(hint, " · ") {
		k, what, _ := strings.Cut(p, " ")
		s := styled(accent, k)
		if what != "" {
			s += styled(faint, " "+what)
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, styled(faint, " • "))
}

// hintRow is the row of key hints along the bottom of the screen, cut to
// width at a whole hint.
func hintRow(hint string, width int) string {
	parts := strings.Split(hint, " · ")
	for n := len(parts); n > 0; n-- {
		l := " " + styleKeys(strings.Join(parts[:n], " · "))
		if Method.StringWidth(l) <= width {
			return l
		}
	}
	return truncate(" "+styleKeys(hint), width)
}
