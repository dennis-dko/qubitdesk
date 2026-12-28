package richtext

import (
	"cmp"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// pictureSign stands in a run where a picture does, so that a line's last
// character is one with a picture at its end as well. No text says it otherwise.
const pictureSign = '\uFFFC'

// maxContentID bounds the id a message calls a file by, as attachments.content_id
// keeps it, and maxWidth how wide a picture can be asked to be.
const (
	maxContentID = 255
	maxWidth     = 2000
)

// picture is a picture standing in a text: a file its message brought with it, by
// the id the message calls it by.
type picture struct {
	id string
	// alt says in words what the picture shows.
	alt string
	// width is how wide it is shown, in pixels; none for as wide as it is.
	width int
	// beside is the side it stands on, left or right, with the words going on
	// beside it; none where it stands among them.
	beside string
}

// ContentID is the id a message calls one of its files by, as a header writes it or
// an address names it, without the brackets around it - or nothing where it is
// none a header can carry.
func ContentID(written string) string {
	id := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(written), "<"), ">"))

	unfit := func(c rune) bool { return c <= ' ' || c > '~' || c == '"' || c == '<' || c == '>' }
	if len(id) > maxContentID || strings.ContainsFunc(id, unfit) {
		return ""
	}

	return id
}

// pictureOf is the picture an element shows. Only one its message brought with it
// has an id: one at an address would be fetched by whoever opens the text, which
// tells the address's owner that it was read, when and from where.
func pictureOf(one *part) picture {
	shown := picture{
		alt:   strings.Join(strings.Fields(withoutControls(attribute(one.attr, "alt"))), " "),
		width: widthOf(attribute(one.attr, "width")),
	}

	if scheme, id, _ := strings.Cut(strings.TrimSpace(attribute(one.attr, "src")), ":"); strings.EqualFold(scheme, "cid") {
		if plain, err := url.PathUnescape(id); err == nil && utf8.ValidString(plain) {
			id = plain
		}

		shown.id = ContentID(id)
	}

	stand := func(side string) {
		if side == "left" || side == "right" {
			shown.beside = side
		}
	}

	stand(strings.ToLower(attribute(one.attr, "align")))

	for class := range strings.FieldsSeq(attribute(one.attr, "class")) {
		if side, named := strings.CutPrefix(class, "align-"); named {
			stand(side)
		}
	}

	for property, value := range declarations(attribute(one.attr, "style")) {
		switch property {
		case "float":
			stand(value)
		case "width":
			shown.width = cmp.Or(widthOf(value), shown.width)
		}
	}

	return shown
}

// pixels is a width in pixels, as an attribute or a style writes one.
var pixels = regexp.MustCompile(`^(\d{1,4})(?:\.\d+)?(?:px)?$`)

// widthOf is the width said, or none where it is no number of pixels or more of
// them than a text is wide anywhere.
func widthOf(said string) int {
	found := pixels.FindStringSubmatch(strings.ToLower(strings.TrimSpace(said)))
	if found == nil {
		return 0
	}

	wide, err := strconv.Atoi(found[1])
	if err != nil || wide > maxWidth {
		return 0
	}

	return wide
}

// words are what stands for a picture the text cannot hold, in brackets, because
// they are its author's about something that is not there; none where nobody
// wrote any.
func (p picture) words() string {
	if p.alt == "" {
		return ""
	}

	return "[" + p.alt + "]"
}

// said is what is written where the picture itself cannot be shown: its words, or
// what its message calls it where nobody wrote any.
func (p picture) said() string {
	return "[" + cmp.Or(p.alt, p.id) + "]"
}

// Pictures are the ids of the pictures in the text, each once.
func (d Document) Pictures() []string {
	var ids []string

	eachRun(d.blocks, func(said run) {
		if said.picture.id != "" && !slices.Contains(ids, said.picture.id) {
			ids = append(ids, said.picture.id)
		}
	})

	return ids
}

func eachRun(blocks []*block, see func(run)) {
	for _, each := range blocks {
		for _, said := range each.runs {
			see(said)
		}

		eachRun(each.blocks, see)
	}
}

// Keeping is the text with those of its pictures there is a file for, which file
// answers for an id with the name the file has: what a picture says in words where
// nobody wrote any. Every other picture is left out for its words, as one at an
// address is when the text is read.
func (d Document) Keeping(file func(id string) (name string, there bool)) Document {
	if len(d.Pictures()) == 0 {
		return d
	}

	left := false
	kept := Document{blocks: keeping(d.blocks, func(shown picture) (picture, bool) {
		name, there := file(shown.id)
		left = left || !there
		shown.alt = cmp.Or(shown.alt, strings.Join(strings.Fields(name), " "))

		return shown, there
	})}

	// Without one, two spaces may stand beside each other and a paragraph may say
	// nothing any more. Reading it again is what puts a text in shape.
	if left {
		return Parse(kept.Markup())
	}

	return kept
}

// WithoutPictures is the text of something that has no files: with the words for each
// of its pictures in the picture's place.
func (d Document) WithoutPictures() Document {
	return d.Keeping(func(string) (string, bool) { return "", false })
}

func keeping(blocks []*block, keep func(picture) (picture, bool)) []*block {
	out := make([]*block, 0, len(blocks))

	for _, each := range blocks {
		copied := *each
		copied.blocks = keeping(each.blocks, keep)
		copied.runs = make([]run, 0, len(each.runs))

		for _, said := range each.runs {
			if said.picture.id != "" {
				shown, there := keep(said.picture)
				if there {
					said.picture = shown
				} else {
					said = run{text: []byte(said.picture.words()), marks: said.marks}
				}
			}

			if len(said.text) > 0 {
				copied.runs = append(copied.runs, said)
			}
		}

		out = append(out, &copied)
	}

	return out
}
