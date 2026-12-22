package model

// ResponseTemplate is an answer written once and sent often - QubitDesk's text
// modules: a subject and a text an agent starts an article from, offered in the
// queue it names or, naming none, in every queue. Both may carry QubitDesk's
// placeholders, filled for the ticket the template is used on. A retired one is
// offered nowhere.
type ResponseTemplate struct {
	ID      uint
	Name    string
	Subject string
	Body    string
	// BodyHTML is Body as somebody formatted it, in the markup richtext writes;
	// empty where words are all there is to it.
	BodyHTML string
	// Comment is a note for whoever keeps the templates; it is no part of an
	// answer.
	Comment string
	QueueID *uint
	Valid   bool
	// InvalidForNow tells an entry that is not Valid withdrawn for a while from one
	// withdrawn for good; see Validity.
	InvalidForNow bool
}

// OfferedIn says whether the template is offered for a ticket in the queue.
func (t ResponseTemplate) OfferedIn(queueID uint) bool {
	return t.Valid && (t.QueueID == nil || *t.QueueID == queueID)
}

// MaxTemplateBodyLength bounds a template's text. Chosen rather than derived,
// as MaxMacroTextLength is: an answer sent often is a few paragraphs, and a
// longer one is pasted by mistake.
const MaxTemplateBodyLength = 10000
