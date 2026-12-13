package logsink

import (
	"bufio"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// One enormous line must not take the log, and then the process, with it.
//
// Capture replaces os.Stdout and os.Stderr with pipes and reads them in two
// goroutines. drain read those with a bufio.Scanner bounded at maxLineBytes, and
// a Scanner does not truncate an over-long line - it stops, with ErrTooLong. The
// loop was `for scanner.Scan()`, so the goroutine simply returned.
//
// Two things follow, and the second is the serious one. Nothing is captured or
// forwarded after that point: no console output, no log screen, no record of
// whatever happens next - and the process log is where this application's
// installer token is read from. Then, once the pipe's buffer fills with the
// output nobody is reading any more, every write to stdout blocks, and the
// application stops in whatever it was doing when it next tried to log.
//
// Measured before the fix rather than reasoned about: writing after the long
// line blocked, and zero records were kept.
//
// maxLineBytes' own comment said what should happen - "something megabytes long
// is a runaway, and truncating beats holding it all" - and truncating is the one
// thing a Scanner will not do.
func TestAnOverLongLineDoesNotStopTheCapture(t *testing.T) {
	// A console that is always drained, so nothing here can block on it and a
	// failure means what it says.
	consoleRead, consoleWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	drained := make(chan struct{})

	go func() { defer close(drained); _, _ = io.Copy(io.Discard, consoleRead) }()

	original := os.Stdout
	os.Stdout = consoleWrite

	sink := New(50)

	restore, err := sink.Capture()
	if err != nil {
		os.Stdout = original

		t.Fatalf("Capture: %v", err)
	}

	captured := os.Stdout

	// Deliberately past the bound, and then ordinary logging - enough of it to
	// outrun any pipe buffer, because the failure this covers is the writes
	// blocking rather than the first one failing.
	long := strings.Repeat("x", maxLineBytes+1024)
	after := `{"level":"ERROR","time":"2026-08-03T10:00:00Z","message":"still logging"}`

	written := make(chan error, 1)

	go func() {
		_, writeErr := captured.WriteString(long + "\n")

		for i := 0; i < 20000 && writeErr == nil; i++ {
			_, writeErr = captured.WriteString(after + "\n")
		}

		written <- writeErr
	}()

	// The bound is what makes a regression report the reason instead of hanging
	// the suite until the whole package times out.
	select {
	case writeErr := <-written:
		if writeErr != nil {
			t.Errorf("writing after an over-long line failed: %v", writeErr)
		}
	case <-time.After(20 * time.Second):
		t.Error("writing to stdout blocked after an over-long line: the drain " +
			"stopped reading and the pipe filled, which stops the application")
	}

	// The records arrive through a goroutine, so this waits for them rather than
	// assuming they are already there.
	kept := 0

	for range 100 {
		kept = len(sink.Query(Query{}).Records)
		if kept > 0 {
			break
		}

		time.Sleep(50 * time.Millisecond)
	}

	restore()

	os.Stdout = original

	_ = consoleWrite.Close()
	<-drained
	_ = consoleRead.Close()

	if kept == 0 {
		t.Fatal("nothing was captured after the over-long line; the drain stopped")
	}
}

// And the over-long line is cut rather than dropped, because a runaway line is
// itself the evidence about whatever produced it.
//
// Tested against readLine directly rather than through Capture: the sink is a
// ring buffer, so a case that writes enough output to prove the pipe does not
// block has by then evicted the line it wanted to look at. Two properties, two
// cases.
func TestAnOverLongLineIsCutAndSaysSo(t *testing.T) {
	const limit = 64

	long := strings.Repeat("x", limit*4)

	reader := bufio.NewReaderSize(strings.NewReader(long+"\nthe next line\n"), 16)

	first, err := readLine(reader, limit)
	if err != nil {
		t.Fatalf("reading the long line: %v", err)
	}

	if !strings.HasSuffix(first, truncationNote) {
		t.Errorf("the cut line does not say it was cut: %q", first)
	}

	if body := strings.TrimSuffix(first, truncationNote); len(body) != limit {
		t.Errorf("kept %d bytes of the line, want %d", len(body), limit)
	}

	// The tail of the long line is dropped rather than left to arrive as lines of
	// its own, which is the difference between one runaway line and hundreds.
	second, err := readLine(reader, limit)
	if err != nil {
		t.Fatalf("reading the line after it: %v", err)
	}

	if second != "the next line" {
		t.Errorf("the line after the long one read %q; the tail of the long one "+
			"was left in the stream", second)
	}
}

// What is kept for the viewer is bounded per line, far below what the console
// is given.
//
// The ring holds DefaultCapacity lines of up to maxLineBytes each, which is
// about two and a half gigabytes, and the lines are not all the application's
// own: the framework logs every request with its full URI, rejected ones
// included, so anybody who can reach the port could fill the ring with half a
// megabyte a request. The console still receives the line as it was cut there;
// the viewer keeps enough of it to read.
func TestAKeptLineIsBoundedWhateverTheLineWas(t *testing.T) {
	sink := New(3)

	sink.Append(Record{Level: "INFO", Message: strings.Repeat("x", 300*1024)})

	kept := sink.Query(Query{}).Records[0].Message

	if len(kept) > maxKeptBytes+len(truncationNote) {
		t.Errorf("kept %d bytes of one line; the bound is %d", len(kept), maxKeptBytes)
	}

	if !strings.HasSuffix(kept, truncationNote) {
		t.Errorf("the kept line does not say it was cut: %.40q", kept[len(kept)-40:])
	}

	// Cut between characters, not inside one: a German line cut through an
	// umlaut would reach the viewer with a replacement character in it. One
	// ASCII byte first, so the two-byte umlauts straddle the bound rather than
	// happening to end on it.
	sink.Append(Record{Level: "INFO", Message: "a" + strings.Repeat("ä", maxKeptBytes)})

	if umlauts := sink.Query(Query{}).Records[1].Message; !utf8.ValidString(umlauts) {
		t.Error("the cut went through the middle of a character")
	}
}

// What the ring keeps of a request is bounded as its line is, whatever address the
// request asked for.
//
// The bound above exists because anybody who can reach the port writes a line of
// their choosing into the log with one request. Keeping the viewer's own polls out
// of the ring gave each record the request its line was written for, and that kept
// the whole address beside the cut message - so one request with a long address
// pinned its length in the ring again, DefaultCapacity times over.
func TestARecordKeepsNoMoreOfARequestThanItsLine(t *testing.T) {
	t.Parallel()

	sink := New(3)

	line := `{"level":"INFO","time":"2026-12-13T00:00:00Z","message":{"method":"GET","uri":"/` +
		strings.Repeat("x", 300*1024) + `","response":404,"response_time":120,"ip":"192.0.2.1"}}`

	sink.drain(strings.NewReader(line+"\n"), io.Discard)

	if !strings.HasPrefix(sink.ring[0].Message, "GET /xxx") {
		t.Fatalf("the line was not read as a request, so this case says nothing: %.60q", sink.ring[0].Message)
	}

	if held := heldBytes(reflect.ValueOf(sink.ring[0])); held > maxKeptBytes+len(truncationNote)+64 {
		t.Errorf("the ring keeps %d bytes of one request; a line is kept to %d", held, maxKeptBytes)
	}
}

// heldBytes counts the bytes of every string a value holds, in unexported fields
// and nested structs too, so that a field Record gains later is counted without
// being named here. Pointers are not followed: a Record holds none but the zone of
// its time.
func heldBytes(v reflect.Value) int {
	switch v.Kind() {
	case reflect.String:
		return v.Len()
	case reflect.Struct:
		total := 0

		for i := range v.NumField() {
			total += heldBytes(v.Field(i))
		}

		return total
	default:
		return 0
	}
}

// A line cut for its length keeps the level it was written at.
//
// GoFr writes the request log at ERROR for an answer of 500 and up, with the
// whole of the URI in it, and a URI may be up to a megabyte long. Cut at
// maxLineBytes the line is no longer JSON, so it was kept as an unlevelled INFO
// line - still on the console and in the viewer, but missing from the very
// filter somebody chooses when they look for what failed.
func TestALineCutForItsLengthKeepsItsLevel(t *testing.T) {
	t.Parallel()

	line := `{"level":"ERROR","time":"2026-10-05T00:00:00Z","message":{"method":"GET","uri":"/api/v1/projects?q=` +
		strings.Repeat("x", maxLineBytes) + `","response":500,"response_time":1200}}`

	read, err := readLine(bufio.NewReader(strings.NewReader(line+"\n")), maxLineBytes)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasSuffix(read, truncationNote) {
		t.Fatalf("the line was not cut, so this case says nothing: %d bytes", len(read))
	}

	record := parse(read)

	if record.Level != "ERROR" || record.unlevelled {
		t.Errorf("a cut ERROR line was kept as level %q (unlevelled %v)", record.Level, record.unlevelled)
	}
}
