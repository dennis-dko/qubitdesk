// Package smtptest is an SMTP server for the tests, without a real one.
//
// What the application asks of a mail server is small: sign in where it is told
// to, take a sender and recipients, and take a message for them. Done here in
// the clear on the loopback address - the one place the application sends in
// the clear - the mailbox package's tests, the integration suite and the browser
// suite all send through a real SMTP conversation and read back what arrived,
// and none of them needs a mail server running. One place, because three copies
// of a server would be three chances to test against a server nobody runs.
package smtptest
