// Package richtext takes a formatted text apart and writes it again: as the
// markup the page shows, as what a mail program shows, as what is printed, and as
// plain text.
//
// What somebody formats reaches others who did not write it - an agent's answer
// a customer, a customer's mail an agent - so nothing of the markup that came in
// is ever passed on. It is read into blocks and runs, and what is handed out is
// written from those: an element, an attribute or a style nobody here knows has
// no way through, because there is nothing to write it with. That is also why
// the same text is always the same markup, whichever browser it was typed in.
//
// Colours and alignment are kept as names rather than as values, so that a red
// word is the red each theme can show, and a mail gets a red of its own.
package richtext
