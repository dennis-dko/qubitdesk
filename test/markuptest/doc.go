// Package markuptest holds markup as browsers, mail programs and word processors
// write it, and how a formatted text that says it is kept.
//
// Two readers answer to it: the server's, internal/support/richtext, and the
// page's own, formattedtext.js, which reads what somebody pastes before the
// server ever sees it. One table for both, because a rule only one of them knew
// would be a text that changes as it is saved.
package markuptest
