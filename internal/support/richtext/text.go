package richtext

import (
	"cmp"
	"strconv"
	"strings"
)

// Text is what the text says without its formatting, for whoever reads it as
// plain text: a search, a mail program that shows no more, a caller of the API.
// A paragraph is set off by an empty line; a list keeps its dashes and numbers,
// a quote its bars, a link the address it leads to, and a picture is what it shows
// in words, in brackets. No line ends in a space,
// though the formatted one may: an editor writes one it is not to lose as a hard
// one, and so every one typed last.
func (d Document) Text() string {
	lines := linesOf(d.blocks, true)
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t")
	}

	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

// linesOf are the lines blocks say, an empty one between two where apart.
func linesOf(blocks []*block, apart bool) []string {
	var lines []string

	for i, each := range blocks {
		if i > 0 && apart {
			lines = append(lines, "")
		}

		lines = append(lines, each.lines()...)
	}

	return lines
}

func (b *block) lines() []string {
	switch b.kind {
	case rule:
		return []string{"----------"}
	case listing:
		return strings.Split(string(b.runs[0].text), "\n")
	case quote:
		return marked(linesOf(b.blocks, true), "> ", "> ")
	case bullets, numbers:
		var lines []string

		for i, entry := range b.blocks {
			bullet := "- "
			if b.kind == numbers {
				bullet = strconv.Itoa(i+1) + ". "
			}

			lines = append(lines, marked(linesOf(entry.blocks, false), bullet, strings.Repeat(" ", len(bullet)))...)
		}

		return lines
	case table:
		lines := make([]string, 0, len(b.blocks))

		for _, line := range b.blocks {
			cells := make([]string, 0, len(line.blocks))
			for _, held := range line.blocks {
				cells = append(cells, strings.Join(linesOf(held.blocks, false), " "))
			}

			lines = append(lines, strings.Join(cells, " | "))
		}

		return lines
	default:
		return strings.Split(b.said(), "\n")
	}
}

// marked is lines with first in front of the first of them and rest in front of
// the others.
func marked(lines []string, first, rest string) []string {
	out := make([]string, 0, len(lines))

	for i, line := range lines {
		mark := rest
		if i == 0 {
			mark = first
		}

		out = append(out, mark+line)
	}

	return out
}

// said is what a paragraph says, each link followed by where it leads unless its
// words say that already.
func (b *block) said() string {
	var said, words strings.Builder

	for i, each := range b.runs {
		text := strings.ReplaceAll(string(each.text), "\u00A0", " ")
		if shown := each.picture; shown.id != "" {
			text = "[" + cmp.Or(shown.alt, shown.id) + "]"
		}

		said.WriteString(text)

		link := each.marks.link
		if link == "" {
			continue
		}

		words.WriteString(text)

		if i+1 < len(b.runs) && b.runs[i+1].marks.link == link {
			continue
		}

		if !tells(words.String(), link) {
			said.WriteString(" <" + link + ">")
		}

		words.Reset()
	}

	return said.String()
}

// tells says whether a link's words are the address it leads to, but for what
// people leave off one.
func tells(words, link string) bool {
	short := func(address string) string {
		for _, scheme := range []string{"https://", "http://", "mailto:", "tel:"} {
			address = strings.TrimPrefix(address, scheme)
		}

		return strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(address, "www."), "/"))
	}

	return short(strings.TrimSpace(words)) == short(link)
}
