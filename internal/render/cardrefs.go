package render

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/kirahowe/relay-tui/internal/core"
)

// cardRefRE is a card in the agent's words: [[card:12]].
var cardRefRE = regexp.MustCompile(`\[\[card:([0-9]{1,18})\]\]`)

// markdownSpecials are escaped in a name put into a reply, so a title
// cannot change how the text round it reads.
var markdownSpecials = strings.NewReplacer(`\`, `\\`, "*", `\*`, "_", `\_`, "`", "\\`", "[", `\[`, "]", `\]`, "<", `\<`, ">", `\>`)

// cardRefName is what the operator reads for card id: the page's title
// when the card is on a page, since that is what they open, else the
// card's title, else "a card" for one this client does not hold.
func cardRefName(b core.Board, id int64) string {
	for _, p := range b.Pages {
		if p.Kind == core.PagePage {
			for _, c := range p.Cards {
				if c == id {
					return pageName(p)
				}
			}
		}
	}
	if c, ok := b.Card(id); ok && strings.TrimSpace(c.Title.Text) != "" {
		return oneLine(cardLine(c.Title.Text, c.Title.Outsider, core.Links{}))
	}
	return "a card"
}

// namedCards is the entries with each [[card:N]] in an agent's reply
// drawn as the card's name, not as markup. The entries are copied, not
// changed.
func namedCards(es []core.Entry, b core.Board) []core.Entry {
	var out []core.Entry
	for i, e := range es {
		if e.Kind != core.Agent || !strings.Contains(e.Text, "[[card:") {
			continue
		}
		if out == nil {
			out = append([]core.Entry(nil), es...)
		}
		out[i].Text = cardRefRE.ReplaceAllStringFunc(e.Text, func(m string) string {
			id, _ := strconv.ParseInt(cardRefRE.FindStringSubmatch(m)[1], 10, 64)
			return markdownSpecials.Replace(cardRefName(b, id))
		})
	}
	if out == nil {
		return es
	}
	return out
}
