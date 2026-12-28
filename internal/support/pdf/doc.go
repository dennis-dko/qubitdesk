// Package pdf writes documents as PDF files, for what is printed, filed or sent
// on: a ticket, or one of its articles. What a document says is handed over as
// blocks - words, lists, tables, pictures -, and this package sets them in lines,
// breaks them where a page ends and writes the file.
//
// It is a package of our own rather than somebody's library because it has little
// to do and the layout, which is most of it, would be ours with any of them. What
// it writes is words, lines, grounds, pictures and links; it reads nothing, and a
// picture reaches it taken apart already.
//
// The letters are the Go fonts, compiled in, so that a document looks the same
// wherever the application runs and needs no font of the machine's. They hold
// Latin, Greek and Cyrillic; a sign they have not, an emoji most of all, is
// printed as an empty box and copied out of the file as the sign it was. A file
// carries the outlines of the letters it uses and of no others.
package pdf
