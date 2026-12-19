// Package imaptest is an IMAP server for the tests, without a real one.
//
// The application reads a mailbox by signing in, opening its inbox, searching
// it and fetching and flagging what it finds. Done here in memory and in the
// clear on the loopback address - the one place the application reads in the
// clear - the mailbox package's tests, the integration suite and the browser
// suite all read through a real IMAP conversation, and none of them needs a
// mail server running. One place, for the reason smtptest is one: each suite
// used to carry its own copy, and three copies of a server are three chances
// to test against a server nobody runs.
package imaptest
