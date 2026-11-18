package render

import (
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/kirahowe/relay-tui/internal/a2ui"
	"github.com/kirahowe/relay-tui/internal/core"
)

// This file draws an A2UI surface (internal/a2ui) as terminal lines, in
// the look of the board: faint rounded boxes and the board's glyphs for
// done and open.
//
// Every string a surface supplies is made safe with the board's own
// functions (cardText, cardLine, noteLines, checkLines), with the
// surface's outsider flag and the live links of the card it is on. A
// string from outside has its links broken, all but the live ones, and its
// rows are in the warning colour. Images, video, audio and any component
// the surface's catalog does not define draw as one line that names the
// type. Nothing is fetched, and no URL a surface holds is shown.
//
// The rows of the finished drawing go through drawn as the last step
// before they are cut to the width, since a row can show an address that
// no single string held: two strings side by side, or a wrap that splits
// a broken link between its scheme and its host.

// rowGap is the columns between the children of a Row.
const rowGap = 2

// A2UI draws surface s in lines at most width wide, for a view outside the
// dashboard. Every string is outside text with no live links. focus, when
// it names a component the root reaches, shows that component on the
// selection bar.
func A2UI(s a2ui.Surface, width int, focus *a2ui.Focus) []string {
	rows, _, _ := surfaceRows(s, true, core.Links{}, width, focus)
	if len(rows) == 0 {
		return rows
	}
	return strings.Split(gate(strings.Join(rows, "\n"), core.Links{}), "\n")
}

// surfaceRows draws s for the board, width wide. outsider and live are the
// card's: every string is made safe with them. selA and selB bound the rows
// the focused component is on, both zero when there is none.
func surfaceRows(s a2ui.Surface, outsider bool, live core.Links, width int, focus *a2ui.Focus) (rows []string, selA, selB int) {
	rows, selA, selB, _ = surfaceDrawing(s, outsider, live, width, focus)
	return rows, selA, selB
}

// surfaceDrawing is surfaceRows and the number of placeholder lines the
// drawing holds.
func surfaceDrawing(s a2ui.Surface, outsider bool, live core.Links, width int, focus *a2ui.Focus) (rows []string, selA, selB, placeholders int) {
	rows, selA, selB, d := drawSurface(s, outsider, live, width, focus)
	return rows, selA, selB, d.placeholders
}

// drawSurface is surfaceRows and the draw that made the rows, which holds
// counts of what it did.
func drawSurface(s a2ui.Surface, outsider bool, live core.Links, width int, focus *a2ui.Focus) (rows []string, selA, selB int, d *surfaceDraw) {
	return drawSurfaceNoted(s, outsider, live, width, focus, nil)
}

// drawSurfaceNoted is drawSurface with a note drawn after each Button, by
// its component id: relay's word on the press of that button. The notes are
// text already made safe and styled.
func drawSurfaceNoted(s a2ui.Surface, outsider bool, live core.Links, width int, focus *a2ui.Focus, notes map[string]string) (rows []string, selA, selB int, d *surfaceDraw) {
	width = max(width, 1)
	d = &surfaceDraw{s: s, outsider: outsider, live: live, focus: focus, notes: notes,
		budget: a2ui.MaxNodes, wanted: map[a2ui.Child]int{}, leasts: map[a2ui.Child]int{}, measuring: map[a2ui.Child]bool{}, needing: map[a2ui.Child]bool{}}
	d.labels = buttonLabels(s)
	if _, ok := s.Root(); !ok {
		d.placeholders++
		return []string{truncate(styled(faint, "waiting for the root component"), width)}, 0, 0, d
	}
	rows, selA, selB = d.node(a2ui.Child{ID: "root"}, width, 0)
	d.raw = append([]string(nil), rows...)
	return fit(drawn(rows, outsider), width), selA, selB, d
}

// buttonLabels is the ids of the Texts that are a Button's child.
func buttonLabels(s a2ui.Surface) map[string]bool {
	out := map[string]bool{}
	for _, c := range s.Components {
		if id, _ := c.Props["child"].(string); s.Kind(c) == "Button" && id != "" {
			out[id] = true
		}
	}
	return out
}

// fit cuts any line wider than width.
func fit(lines []string, width int) []string {
	for i, l := range lines {
		if Method.StringWidth(l) > width {
			lines[i] = truncate(l, width)
		}
	}
	return lines
}

// buttonSpan is the rows a, up to z, that Button id drew, counted from the
// top of the rows of the component being built.
type buttonSpan struct {
	id   string
	a, z int
}

// shift moves the spans found since mark down by off rows: the component
// that held them put its own rows above.
func (d *surfaceDraw) shift(mark, off int) {
	for i := mark; i < len(d.found); i++ {
		d.found[i].a += off
		d.found[i].z += off
	}
}

// Buttons is the rows each Button of the drawing took, a up to z, by its
// id, as the drawing laid them out with the real focus, edit and notes.
// The first Button drawn under an id has it.
func (d *surfaceDraw) Buttons() map[string][2]int {
	var out map[string][2]int
	for _, f := range d.found {
		if f.z <= f.a {
			continue
		}
		if out == nil {
			out = map[string][2]int{}
		}
		if _, ok := out[f.id]; !ok {
			out[f.id] = [2]int{f.a, f.z}
		}
	}
	return out
}

type surfaceDraw struct {
	s        a2ui.Surface
	outsider bool
	live     core.Links
	focus    *a2ui.Focus
	labels   map[string]bool   // ids of the Texts that are a Button's label
	notes    map[string]string // words drawn after a Button, by its id
	found    []buttonSpan      // the rows each Button drew, relative to the rows being built

	budget       int                 // component visits left
	visits       int                 // component visits so far
	placeholders int                 // placeholder lines drawn so far
	wanted       map[a2ui.Child]int  // widths components asked for, by want
	leasts       map[a2ui.Child]int  // narrowest widths, by least
	raw          []string            // the rows before drawn and fit
	measuring    map[a2ui.Child]bool // components want is working out
	needing      map[a2ui.Child]bool // components least is working out
}

// text is a string from the surface, safe to print. It may hold line
// breaks.
func (d *surfaceDraw) text(s string) string { return cardText(s, d.outsider, d.live) }

// line is a string from the surface on one line, safe to print.
func (d *surfaceDraw) line(s string) string { return cardLine(s, d.outsider, d.live) }

// note is a one-line faint remark in brackets, such as a placeholder.
func (d *surfaceDraw) note(text string, width int) []string {
	d.placeholders++
	return []string{truncate(styled(faint, "["+text+"]"), width)}
}

// node draws one component at most width wide. Each component the root
// reaches is drawn once. selA and selB are the rows of the result that the
// focused component is on, both zero when it is not there.
func (d *surfaceDraw) node(ch a2ui.Child, width, depth int) (lines []string, selA, selB int) {
	d.visits++
	if d.budget--; d.budget < 0 {
		return d.note("…", width), 0, 0
	}
	c, ok := d.s.Components[ch.ID]
	if !ok {
		return d.leaf(ch, width), 0, 0
	}
	if depth > a2ui.MaxDepth {
		return d.note("too deep", width), 0, 0
	}
	switch d.s.Kind(c) {
	case "Column":
		lines, selA, selB = d.column(c, ch.Scope, width, depth)
	case "Row":
		lines, selA, selB = d.row(d.s.Children(c, ch.Scope), width, depth)
	case "List":
		if dir, _ := c.Props["direction"].(string); dir == "horizontal" {
			lines, selA, selB = d.row(d.s.Children(c, ch.Scope), width, depth)
		} else {
			lines, selA, selB = d.column(c, ch.Scope, width, depth)
		}
	case "Card":
		lines, selA, selB = d.card(c, ch.Scope, width, depth)
	case "Divider":
		lines = d.divider(c, width)
	case "Button":
		lines = d.button(c, ch.Scope, width, depth)
	default:
		lines = d.leaf(ch, width)
		if d.s.Kind(c) == "" {
			return lines, 0, 0
		}
	}
	if d.focus != nil && d.focus.ID == c.ID && d.focus.Scope == ch.Scope {
		if d.s.Kind(c) == "ChoicePicker" {
			// Only the highlighted option is on the bar: the options are a
			// list of their own, walked with the arrows.
			opt := d.optionRow(c, ch.Scope, d.focus.Opt, width)
			if opt >= 0 && opt < len(lines) {
				lines[opt] = barRow(lines[opt], width)
				return lines, opt, opt + 1
			}
		}
		for i, l := range lines {
			lines[i] = barRow(l, width)
		}
		selA, selB = 0, len(lines)
	}
	return lines, selA, selB
}

// leaf draws a component that has no children to lay out: text, a
// checkbox, a field or a picker, or the placeholder for a component that
// is missing or that the catalog does not define.
func (d *surfaceDraw) leaf(ch a2ui.Child, width int) []string {
	c, ok := d.s.Components[ch.ID]
	if !ok {
		return d.note("missing "+truncate(d.line(ch.ID), 24), width)
	}
	switch d.s.Kind(c) {
	case "Text":
		return d.textLines(c, ch.Scope, width)
	case "CheckBox":
		label := d.s.String(ch.Scope, c.Props["label"])
		done, _ := d.s.Bool(ch.Scope, c.Props["value"])
		return checkLines(core.CardElem{CardText: core.CardText{Text: label, Outsider: d.outsider}, Done: done}, d.live, width)
	case "TextField":
		return d.textField(c, ch.Scope, width, d.focus != nil && d.focus.ID == c.ID && d.focus.Scope == ch.Scope && d.focus.Edit != nil)
	case "ChoicePicker":
		return d.choices(c, ch.Scope, width)
	}
	name := strings.ToLower(c.Type)
	return d.note(truncate(d.line(name), 24)+" not shown", width)
}

// wantRoom is the width a leaf is drawn at to find the width it asks for.
const wantRoom = 1 << 14

// want is the width a component asks for when it has all the room it likes.
// A leaf is drawn once, without the focus, and its widest row is the
// answer. A column asks for its widest child, a row for its children side
// by side with the gaps, a box for its child and four, the root card for
// its child, and a divider for one. The answers are kept. A component
// that is already being worked out, or is past the depth limit, asks for
// one, so a surface that is not Resolved cannot loop here.
func (d *surfaceDraw) want(ch a2ui.Child, depth int) int {
	if w, ok := d.wanted[ch]; ok {
		return w
	}
	if depth > a2ui.MaxDepth || d.measuring[ch] {
		return 1
	}
	d.measuring[ch] = true
	w := d.asks(ch, depth)
	delete(d.measuring, ch)
	d.wanted[ch] = w
	return w
}

// least is the narrowest a component can be drawn without losing text. A
// leaf needs the narrowest width at which what it shows keeps every
// non-space character (leafLeast), a box its child and four, a column its
// widest child. A row can stack its children, so it needs no more than its
// widest. The answers are kept, and a component being worked out asks for
// one.
func (d *surfaceDraw) least(ch a2ui.Child, depth int) int {
	if w, ok := d.leasts[ch]; ok {
		return w
	}
	if depth > a2ui.MaxDepth || d.needing[ch] {
		return 1
	}
	d.needing[ch] = true
	w := d.needs(ch, depth)
	delete(d.needing, ch)
	d.leasts[ch] = w
	return w
}

func (d *surfaceDraw) needs(ch a2ui.Child, depth int) int {
	c, ok := d.s.Components[ch.ID]
	if !ok {
		return 2
	}
	kind := d.s.Kind(c)
	widest := 1
	kids := d.s.Children(c, ch.Scope)
	for _, k := range kids {
		widest = max(widest, d.least(k, depth+1))
	}
	switch kind {
	case "Column", "List", "Row":
		return widest
	case "Card":
		if depth == 0 {
			return widest
		}
		return max(widest+4, minBox)
	case "Divider":
		return 1
	case "Button":
		return widest + 4
	}
	return d.leafLeast(ch, d.want(ch, depth))
}

// words is the runs of non-space characters in rows, in order, with styles
// and links taken out.
func words(rows []string) []string {
	return strings.Fields(osc8RE.ReplaceAllString(ansiPlain(strings.Join(rows, "\n")), ""))
}

// leafLeast is the narrowest width, up to want, at which a leaf drawn and
// cut to that width still has every word, whole and in order, that it has
// at width want. A word split over two rows has the same characters but
// not the same words, so a hanging marker or a squeezed label does not
// count as whole. It is found by bisection, and then checked: if whole is
// not monotone for some text, the width steps up until it holds.
func (d *surfaceDraw) leafLeast(ch a2ui.Child, want int) int {
	held := d.placeholders
	defer func() { d.placeholders = held }()
	ref := words(d.leaf(ch, wantRoom))
	whole := func(w int) bool { return slices.Equal(words(fit(d.leaf(ch, w), w)), ref) }
	lo, hi := 1, max(want, 1)
	for lo < hi {
		if mid := (lo + hi) / 2; whole(mid) {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	for lo < want+8 && !whole(lo) {
		lo++
	}
	return lo
}

func (d *surfaceDraw) asks(ch a2ui.Child, depth int) int {
	c, ok := d.s.Components[ch.ID]
	kind := ""
	if ok {
		kind = d.s.Kind(c)
	}
	var kids []a2ui.Child
	if ok {
		kids = d.s.Children(c, ch.Scope)
	}
	widest, total := 1, 0
	for _, k := range kids {
		w := d.want(k, depth+1)
		widest = max(widest, w)
		total += w
	}
	switch kind {
	case "Column":
		return widest
	case "List":
		if dir, _ := c.Props["direction"].(string); dir != "horizontal" {
			return widest
		}
		fallthrough
	case "Row":
		return max(total+rowGap*max(len(kids)-1, 0), 1)
	case "Card":
		if depth == 0 {
			return widest
		}
		return max(widest+4, minBox)
	case "Divider":
		return 1
	case "Button":
		return widest + 4
	}
	held := d.placeholders
	w := 1
	for _, l := range d.leaf(ch, wantRoom) {
		w = max(w, Method.StringWidth(l))
	}
	d.placeholders = held
	return w
}

// textLines draws Text. A caption is faint plain text. A body is drawn as
// a note card's text is: dressed with **bold**, # headings and - list
// lines when the surface is not from outside, and as sent when it is.
// Every variant keeps every line break, and none is Markdown.
func (d *surfaceDraw) textLines(c a2ui.Component, sc a2ui.Scope, width int) []string {
	raw := d.s.String(sc, c.Props["text"])
	if raw == "" {
		return nil
	}
	// A button's label is never drawn as a link, live or not: a click on
	// what looks like a button must not open an address.
	live := d.live
	if d.labels[c.ID] {
		live = core.Links{}
	}
	var out []string
	if v, _ := c.Props["variant"].(string); v == "caption" {
		for _, l := range strings.Split(cardText(raw, d.outsider, live), "\n") {
			if l == "" {
				out = append(out, "")
				continue
			}
			out = append(out, wrap(styled(faint, l), width)...)
		}
	} else {
		out = noteLines(raw, d.outsider, live, width)
	}
	if d.outsider {
		for i, l := range out {
			if l != "" {
				out[i] = recolour(l, warnColour)
			}
		}
	}
	return out
}

func (d *surfaceDraw) column(c a2ui.Component, sc a2ui.Scope, width, depth int) (out []string, selA, selB int) {
	for _, k := range d.s.Children(c, sc) {
		mark := len(d.found)
		lines, a, b := d.node(k, width, depth+1)
		d.shift(mark, len(out))
		if b > a && selB == 0 {
			selA, selB = len(out)+a, len(out)+b
		}
		out = append(out, lines...)
	}
	return out, selA, selB
}

// card draws Card as a box that fills the width it is given. The root Card has no box: the card it is on
// has a frame already.
func (d *surfaceDraw) card(c a2ui.Component, sc a2ui.Scope, width, depth int) (out []string, selA, selB int) {
	framed := depth > 0
	inner := width
	if framed && boxed(width) {
		inner = width - 4
	}
	var lines []string
	first := len(d.found)
	for _, k := range d.s.Children(c, sc) {
		mark := len(d.found)
		kl, a, b := d.node(k, inner, depth+1)
		d.shift(mark, len(lines))
		if b > a && selB == 0 {
			selA, selB = len(lines)+a, len(lines)+b
		}
		lines = append(lines, kl...)
	}
	if !framed {
		return lines, selA, selB
	}
	if boxed(width) {
		d.shift(first, 1) // the box's top border
		if selB > 0 {
			selA, selB = selA+1, selB+1
		}
	}
	return box("", lines, width), selA, selB
}

func (d *surfaceDraw) divider(c a2ui.Component, width int) []string {
	if axis, _ := c.Props["axis"].(string); axis == "vertical" {
		return []string{styled(faint, "│")}
	}
	return []string{styled(faint, strings.Repeat("─", width))}
}

// maxWeight caps a layout weight, so the sums that share a row's room
// stay finite whatever number a surface holds.
const maxWeight = 1e6

// weightOf is a component's layout weight: zero when it has none or when
// the number is not finite or not positive, and at most maxWeight.
func (d *surfaceDraw) weightOf(id string) float64 {
	c, ok := d.s.Components[id]
	if !ok {
		return 0
	}
	w, _ := c.Props["weight"].(float64)
	if math.IsNaN(w) || math.IsInf(w, 0) || w <= 0 {
		return 0
	}
	return min(w, maxWeight)
}

// isVertical says the child is a divider that runs down.
func (d *surfaceDraw) isVertical(id string) bool {
	c, ok := d.s.Components[id]
	if !ok || d.s.Kind(c) != "Divider" {
		return false
	}
	axis, _ := c.Props["axis"].(string)
	return axis == "vertical"
}

// row lays children side by side. A child with no weight gets the width
// it wants, or less when they do not all fit (the widest give way first).
// What is left over is shared among the weighted children by weight. When
// there is not room for every child, they stack.
func (d *surfaceDraw) row(kids []a2ui.Child, width, depth int) (out []string, selA, selB int) {
	n := len(kids)
	if n == 0 {
		return nil, 0, 0
	}
	avail := width - rowGap*(n-1)
	wants, floors := make([]int, n), make([]int, n)
	weight := make([]float64, n)
	for i, k := range kids {
		weight[i] = d.weightOf(k.ID)
		floors[i] = d.least(k, depth+1)
		wants[i] = max(d.want(k, depth+1), floors[i])
	}
	if avail < sum(floors) {
		// A child squeezed to less than it needs would lose text, so the
		// children go one under another.
		for _, k := range kids {
			mark := len(d.found)
			lines, a, b := d.node(k, width, depth+1)
			d.shift(mark, len(out))
			if b > a && selB == 0 {
				selA, selB = len(out)+a, len(out)+b
			}
			out = append(out, lines...)
		}
		return out, selA, selB
	}
	alloc := allot(wants, floors, weight, avail)
	cols := make([][]string, n)
	height := 0
	for i, k := range kids {
		if d.isVertical(k.ID) {
			continue
		}
		lines, a, b := d.node(k, alloc[i], depth+1)
		if b > a && selB == 0 {
			selA, selB = a, b
		}
		cols[i] = fit(lines, alloc[i])
		height = max(height, len(cols[i]))
	}
	for i, k := range kids {
		if d.isVertical(k.ID) {
			for range max(height, 1) {
				cols[i] = append(cols[i], styled(faint, "│"))
			}
		}
	}
	height = max(height, 1)
	out = make([]string, height)
	for r := range out {
		var b strings.Builder
		for i := range cols {
			l := ""
			if r < len(cols[i]) {
				l = truncate(cols[i][r], alloc[i])
			}
			b.WriteString(l)
			if i < n-1 {
				b.WriteString(strings.Repeat(" ", alloc[i]-Method.StringWidth(l)+rowGap))
			}
		}
		out[r] = b.String()
	}
	return selfContained(out), selA, selB
}

func sum(xs []int) int {
	t := 0
	for _, x := range xs {
		t += x
	}
	return t
}

// allot shares avail columns among a row's children. A child with no
// weight gets the width it wants, or less when they do not all fit, the
// widest giving way first; no child gets less than its floor, which the
// caller has kept within avail in all and within the child's want. What is
// left over is shared among the weighted children by weight, who start at
// their floors.
func allot(want, floor []int, weight []float64, avail int) []int {
	n := len(want)
	base := make([]int, n)
	var weighted float64
	for i := range want {
		weighted += weight[i]
		if weight[i] > 0 {
			base[i] = floor[i]
			continue
		}
		base[i] = max(min(want[i], avail), floor[i])
	}
	alloc := shrink(base, floor, avail)
	if left := avail - sum(alloc); left > 0 && weighted > 0 {
		given := 0
		for i := range alloc {
			if weight[i] > 0 {
				share := int(float64(left) * weight[i] / weighted)
				alloc[i] += share
				given += share
			}
		}
		for i := 0; given < left && i < n; i++ {
			if weight[i] > 0 {
				alloc[i]++
				given++
			}
		}
	}
	return alloc
}

// shrink returns widths no larger than want and no smaller than floor that
// add up to at most total, cutting the widest first. The floors must add up
// to no more than total.
func shrink(want, floor []int, total int) []int {
	out := append([]int(nil), want...)
	if sum(out) <= total {
		return out
	}
	at := func(l int) int {
		t := 0
		for i, w := range want {
			t += max(floor[i], min(w, l))
		}
		return t
	}
	level := sort.Search(total+1, func(l int) bool { return at(l) > total }) - 1
	for i, w := range want {
		out[i] = max(floor[i], min(w, level))
	}
	for i := 0; sum(out) < total && i < len(out); i++ {
		if out[i] < want[i] {
			out[i]++
		}
	}
	return out
}

// button draws Button as its child between brackets: bold and in the
// accent colour for the primary variant, faint brackets otherwise. It is
// never underlined and carries no link, so it cannot be taken for one.
func (d *surfaceDraw) button(c a2ui.Component, sc a2ui.Scope, width, depth int) []string {
	inner := max(width-4, 1)
	var body []string
	for _, k := range d.s.Children(c, sc) {
		lines, _, _ := d.node(k, inner, depth+1)
		body = append(body, lines...)
	}
	if len(body) == 0 {
		body = []string{""} // an empty label: the brackets alone
	}
	frame := faint
	if variant, _ := c.Props["variant"].(string); variant == "primary" {
		frame = accent | bold
	}
	// The focused button says whether a press is taken yet: lit when it is,
	// and "ready in a moment" until then, so a key refused for being too soon
	// is never silent.
	var notes []string
	if n := d.notes[c.ID]; n != "" {
		notes = append(notes, n)
	}
	if f := d.focus; f != nil && f.ID == c.ID {
		switch {
		case f.Unarmed:
			notes = append(notes, styled(faint|italic, "ready in a moment"))
		case f.Armed:
			frame = accent | bold
		}
	}
	// A label that wraps keeps one pair of brackets: the opening one on
	// its first row, the closing one on its last. The label's own square
	// brackets are drawn as ⟦ and ⟧, so "Remove ] [ Approve" can never read
	// as two buttons side by side (relay#148).
	var out []string
	body = labelBrackets(body)
	for i, l := range body {
		open, shut := "  ", ""
		if i == 0 {
			open = styled(frame, "[ ")
		}
		if i == len(body)-1 {
			shut = styled(frame, " ]")
		}
		out = append(out, open+truncate(l, inner)+shut)
	}
	if len(notes) > 0 && len(out) > 0 {
		out[len(out)-1] += "  " + strings.Join(notes, "  ")
	}
	d.found = append(d.found, buttonSpan{c.ID, 0, len(out)})
	return out
}

// markupRE finds an escape sequence of a style or a link, which a label's
// brackets are read through.
var markupRE = regexp.MustCompile("\x1b\\[[0-9;]*m|\x1b\\]8;;[^\x07\x1b]*\x07")

// labelBrackets is a button label's rows with each "]" that is followed
// by a "[" (after spaces, line breaks and styles only) made a ⟧ and that
// "[" a ⟦, mathematical white square brackets, which no button's frame is
// drawn with. Brackets that do not meet that way stay as they are: a
// defanged link's "[.]" is one.
func labelBrackets(rows []string) []string {
	text := strings.Join(rows, "\n")
	rs := []rune(text)
	// visible are the positions of the characters that are not styles.
	var visible []int
	for i := 0; i < len(rs); {
		if loc := markupRE.FindStringIndex(string(rs[i:])); loc != nil && loc[0] == 0 {
			i += len([]rune(string(rs[i:])[:loc[1]]))
			continue
		}
		visible = append(visible, i)
		i++
	}
	for k := 0; k < len(visible); k++ {
		if !isShut(rs[visible[k]]) {
			continue
		}
		j := k + 1
		for j < len(visible) && (unicode.IsSpace(rs[visible[j]]) || unicode.Is(unicode.Z, rs[visible[j]])) {
			j++
		}
		if j < len(visible) && isOpen(rs[visible[j]]) {
			rs[visible[k]], rs[visible[j]] = '⟧', '⟦'
			k = j
		}
	}
	return strings.Split(string(rs), "\n")
}

// roundBrackets are the parentheses and braces, which a button's frame is
// never mistaken for, ASCII and fullwidth.
const roundBrackets = "(){}（）｛｝﹙﹚﹛﹜"

// isShut says r is a closing bracket a reader could take for the "]" of a
// button: any closing punctuation (Pe), such as the fullwidth ］ or ⁆, but
// not a parenthesis or a brace.
func isShut(r rune) bool { return unicode.Is(unicode.Pe, r) && !strings.ContainsRune(roundBrackets, r) }

// isOpen is isShut for the "[" that starts a button (Ps).
func isOpen(r rune) bool { return unicode.Is(unicode.Ps, r) && !strings.ContainsRune(roundBrackets, r) }

// ansiPlain is a line without its styles.
func ansiPlain(l string) string { return sgrRE.ReplaceAllString(l, "") }

// emptyField is how many cells an empty text field draws between its
// brackets.
const emptyField = 16

// textField draws a label and the field's value in brackets: a faint
// placeholder when it is empty, dots for an obscured field, and a box for
// long text.
func (d *surfaceDraw) textField(c a2ui.Component, sc a2ui.Scope, width int, editing bool) []string {
	label := d.line(d.s.String(sc, c.Props["label"]))
	value := d.text(d.s.String(sc, c.Props["value"]))
	if editing {
		// Typing in place: the text, with the cursor drawn at its place.
		typed := []rune(strings.ReplaceAll(*d.focus.Edit, "\n", " "))
		at := min(max(d.focus.EditAt, 0), len(typed))
		head := styled(bold, label+" ") + styled(faint, "[")
		room := width - Method.StringWidth(label+" [") - 1 // the closing bracket
		if cursorWidth(typed, at) <= room {
			return []string{truncate(head+d.editedText(typed, at, room)+styled(faint, "]"), width)}
		}
		// Too long for the line with its label: the label goes above, and
		// the field shows the stretch of the text the cursor is in.
		room = max(width-3, 1) // "[", "]" and the cell after the text
		return []string{
			truncate(styled(bold, label), width),
			truncate(styled(faint, "[")+d.editedText(typed, at, room)+styled(faint, "]"), width),
		}
	}
	variant, _ := c.Props["variant"].(string)
	shown := value
	if variant == "obscured" {
		shown = strings.Repeat("•", min(len([]rune(value)), 12))
	}
	if variant == "longText" {
		var body []string
		for _, l := range strings.Split(shown, "\n") {
			body = append(body, wrap(l, max(width-4, 1))...)
		}
		if shown == "" {
			body = []string{styled(faint, d.line(d.s.String(sc, c.Props["placeholder"])))}
		}
		return box(label, body, width)
	}
	shown = strings.ReplaceAll(shown, "\n", " ")
	if shown == "" {
		shown = styled(faint, d.line(d.s.String(sc, c.Props["placeholder"])))
		if ansiPlain(shown) == "" {
			// An empty field is a visible space to type into.
			shown = strings.Repeat(" ", emptyField)
		}
	}
	return []string{truncate(styled(faint, label+" ")+styled(faint, "[")+shown+styled(faint, "]"), width)}
}

// choices draws ChoicePicker: the label, then each option with a mark for
// whether it is chosen. The chips display runs the options together on
// wrapped lines, the chosen ones in the accent colour.
func (d *surfaceDraw) choices(c a2ui.Component, sc a2ui.Scope, width int) []string {
	var out []string
	if label := d.line(d.s.String(sc, c.Props["label"])); label != "" {
		out = append(out, truncate(styled(bold, label), width))
	}
	chosen := map[string]bool{}
	for _, v := range d.s.Strings(sc, c.Props["value"]) {
		chosen[v] = true
	}
	multi := false
	if v, _ := c.Props["variant"].(string); v == "multipleSelection" {
		multi = true
	}
	chips := false
	if v, _ := c.Props["displayStyle"].(string); v == "chips" {
		chips = true
	}
	opts, _ := c.Props["options"].([]any)
	var chipText []string
	for i, o := range opts {
		if i >= a2ui.MaxItems {
			break
		}
		m, _ := o.(map[string]any)
		label := d.line(d.s.String(sc, m["label"]))
		on := chosen[a2ui.Text(m["value"])]
		switch {
		case chips && on:
			chipText = append(chipText, styled(accent|bold, "● "+label))
		case chips:
			chipText = append(chipText, styled(faint, "○ "+label))
		default:
			mark := "( )"
			switch {
			case multi && on:
				mark = styled(okColour, "[x]")
			case multi:
				mark = styled(faint, "[ ]")
			case on:
				mark = styled(okColour, "(•)")
			default:
				mark = styled(faint, "( )")
			}
			out = append(out, hang(mark+" ", label, width)...)
		}
	}
	if chips && len(chipText) > 0 {
		out = append(out, wrap(strings.Join(chipText, "  "), width)...)
	}
	return out
}

// optionRow is the row of the lines choices draws that option opt is on,
// or -1: the label is the first row when there is one, and an option that
// wraps takes more than one.
func (d *surfaceDraw) optionRow(c a2ui.Component, sc a2ui.Scope, opt, width int) int {
	row := 0
	if label := d.line(d.s.String(sc, c.Props["label"])); label != "" {
		row++
	}
	if v, _ := c.Props["displayStyle"].(string); v == "chips" {
		return -1
	}
	opts, _ := c.Props["options"].([]any)
	for i, o := range opts {
		if i >= a2ui.MaxItems {
			break
		}
		if i == opt {
			return row
		}
		m, _ := o.(map[string]any)
		row += len(hang("( ) ", d.line(d.s.String(sc, m["label"])), width))
	}
	return -1
}

// OutsideLine is s as one line of outside text, safe to print: what does
// not print is escaped, line breaks are shown as \n, and every link is
// broken. It is for a message that quotes a string from outside, such as
// an error about a file.
func OutsideLine(s string) string { return cardLine(s, true, core.Links{}) }

// A2UIName is the line that names surface s, for a view that shows more
// than one. The id is a string from the surface, so it is escaped and
// defanged as the rest are.
func A2UIName(s a2ui.Surface, width int) string {
	return truncate(styled(faint, "surface "+cardLine(s.ID, true, core.Links{})), max(width, 1))
}

// cursorWidth is the cells the text takes with the cursor's cell: the cursor
// sits on the character at, or after the text.
func cursorWidth(typed []rune, at int) int {
	return Method.StringWidth(string(typed)) + map[bool]int{true: 1}[at >= len(typed)]
}

// cursorStyle draws the cursor cell. It is not just reverse video: a focused
// line is on a bar that is reverse video itself when the terminal's colours
// are unknown, so the cursor is also bold and underlined, and shows either
// way.
const cursorStyle = reverse | bold | underline

// editedText is the text being typed in with the cursor at its place, at
// most room cells wide: the cell under the cursor (a space after the end) is
// drawn in cursorStyle, and when the text is longer than the room the
// stretch around the cursor shows, with the cursor in sight.
func (d *surfaceDraw) editedText(typed []rune, at, room int) string {
	return editedText(typed, at, room)
}

// editedText is the method's body, for a caller with no surface.
func editedText(typed []rune, at, room int) string {
	under := " "
	rest := typed[min(at+1, len(typed)):]
	if at < len(typed) {
		under = string(typed[at])
	}
	room = max(room, 1)
	// The cursor's cell first, then as much of what comes before it as fits,
	// then as much of what comes after.
	before := Method.TruncateLeft(string(typed[:at]), max(Method.StringWidth(string(typed[:at]))-(room-1), 0), "")
	left := room - 1 - Method.StringWidth(before)
	after := truncate(string(rest), max(left, 0))
	own := func(s string) string { return cardLine(s, false, core.Links{}) } // the operator's own words
	return own(before) + styled(cursorStyle, own(under)) + own(after)
}
