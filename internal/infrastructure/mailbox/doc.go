// Package mailbox speaks to the mail servers: it signs in to the mailboxes
// tickets arrive through, over IMAP, and hands what the installation sends to
// its outgoing server, over SMTP.
//
// It speaks IMAP through github.com/emersion/go-imap/v2, decided on 2026-11-23
// (K7) rather than written here: an IMAP client is a parser of whatever a remote
// server sends - literals, untagged responses, nested body structures - and has
// to hold up against every server an installation reads from, where a client
// written here would have been the largest parser of untrusted input in the tree,
// tested against the one server a test starts. The library's v2 line is still
// marked a beta, and it is the line being developed, while v1 has not released
// since 2022. POP3 is left out: it keeps no seen flag on the server, so a
// fetcher has to delete what it read or remember it.
//
// SMTP is the standard library's net/smtp, as K7 decided, because sending is a
// short conversation whose replies are three digits and a line; it speaks
// PLAIN, and LOGIN is written here, because Exchange Online offers nothing
// else beside XOAUTH2.
//
// What is sent is written with go-message, and what arrives is taken apart here.
// The library holds a message to the rules and refuses it whole where one line
// breaks them - a field without its colon, a charset it does not know, a part
// nothing closes - and what arrives was written by every program there is. A
// message refused is a customer nobody answers, so Parse refuses none.
//
// Every connection is dialled here with the caller's context, and none of its
// deadlines can be set past the caller's - the library sets its own while it
// waits for each answer - so a mailbox that does not answer holds nothing up past
// it, without a goroutine of its own to close the connection, which the count
// CLAUDE.md keeps of them would otherwise have to grow by.
package mailbox
