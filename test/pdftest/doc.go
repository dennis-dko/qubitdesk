// Package pdftest reads a PDF the application wrote back into what stands on its
// pages - words, links, pictures and grounds, each with where it stands -, so that
// a test says what somebody holding the printed page would see.
//
// It reads a file the way any reader does, from the table at its end, and knows
// nothing of how the application writes one: a number, a place or a length that is
// wrong in the file fails the test that reads it. It knows no more of PDF than the
// application uses, and says so where it meets more.
package pdftest
