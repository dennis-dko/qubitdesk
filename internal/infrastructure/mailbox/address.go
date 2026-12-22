package mailbox

import (
	"crypto/sha256"
	"fmt"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// An address and an id as they are found in a field nobody could parse, and
// what stands between angle brackets there.
var (
	addressInText = regexp.MustCompile(`[^\s<>()\[\]",;:]+@[^\s<>()\[\]",;:]+`)
	inBrackets    = regexp.MustCompile(`<([^<>]*)>`)
)

// addresses reads a header's list of addresses: as RFC 5322 writes one, and
// where that cannot be read, as the programs mean it that never quote a name -
// "Müller, Jörg <jo@example.com>", an address as its own name, a department in
// square brackets. What holds no address is none.
func addresses(field string) []model.MailAddress {
	var read []model.MailAddress

	if list, err := mail.ParseAddressList(field); err == nil {
		for _, address := range list {
			read = append(read, model.MailAddress{Name: nameOf(address.Name), Address: address.Address})
		}

		return read
	}

	var held []string // what stood before a comma that belongs to a name

	for _, entry := range apart(field, ",;") {
		at := strings.LastIndexByte(entry, '<')

		found := addressInText.FindStringIndex(entry[max(at, 0):])
		if found == nil {
			held = append(held, strings.TrimSpace(entry))

			continue
		}

		start, end := max(at, 0)+found[0], max(at, 0)+found[1]

		name := emptyBrackets.Replace(entry[:start] + entry[end:])
		if at >= 0 {
			name = entry[:at]
		}

		if name = nameOf(name); name != "" {
			name = nameOf(strings.Join(append(held, name), ", "))
		}

		held = nil
		read = append(read, model.MailAddress{
			Name: name, Address: strings.TrimRight(strings.TrimLeft(entry[start:end], "'"), "'."),
		})
	}

	return read
}

// emptyBrackets are what is left of brackets that held an address.
var emptyBrackets = strings.NewReplacer("()", "", "[]", "")

// nameOf is a name as it is shown: read out of the encoded words it may be
// written in, inside quotes as well, and without the quotes or the brackets
// around all of it.
func nameOf(written string) string {
	name := strings.Trim(words(readable(written)), ` "'`)

	if strings.HasPrefix(name, "(") && strings.Index(name, ")") == len(name)-1 {
		name = name[1 : len(name)-1]
	}

	return name
}

// ids are the message ids a field names, bare: what stands in angle brackets, or
// the words of a field that has none, each only where it is one, with an @. A
// message that names more than maxReferences names the oldest first, and the
// latest are kept.
func ids(field string) []string {
	var read []string

	for _, found := range inBrackets.FindAllStringSubmatch(field, -1) {
		read = append(read, strings.Join(strings.Fields(found[1]), ""))
	}

	if len(read) == 0 {
		read = strings.FieldsFunc(field, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
	}

	read = slices.DeleteFunc(read, func(id string) bool { return !strings.Contains(id, "@") })
	read = read[max(0, len(read)-maxReferences):]

	for i, id := range read {
		read[i] = kept(id)
	}

	return read
}

// kept is an id as an article keeps it: one longer than that as its beginning
// and a digest of all of it, so that two that begin alike stay two, and an
// answer naming one finds it.
func kept(id string) string {
	if len(id) <= model.MaxMessageIDLength {
		return id
	}

	digest := fmt.Sprintf("~%x", sha256.Sum256([]byte(id)))

	return strings.ToValidUTF8(id[:model.MaxMessageIDLength-len(digest)], "") + digest
}

// maxReferences is how many ids of a message's thread are followed, each a
// question to the database: more than any thread somebody answers by hand.
const maxReferences = 100
