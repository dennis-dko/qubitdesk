package harness

import (
	"net"
	"slices"
	"testing"
)

// taken takes that many ports from the blocks, and none of them twice.
func taken(t *testing.T, from *portBlocks, count int) []int {
	t.Helper()

	given := make([]int, 0, count)

	for range count {
		port, err := from.take()
		if err != nil {
			t.Fatal(err)
		}

		if slices.Contains(given, port) {
			t.Fatalf("port %d was given out twice", port)
		}

		given = append(given, port)
	}

	return given
}

// anotherProcess is what a suite running beside this one gives its ports out from.
func anotherProcess(t *testing.T) *portBlocks {
	t.Helper()

	other := &portBlocks{}

	t.Cleanup(func() {
		for _, listener := range other.held {
			_ = listener.Close()
		}
	})

	return other
}

// Suites that run beside each other are never given the same port, nor one a system may
// give to whatever asks it for any.
func TestNoPortIsGivenToTwoProcesses(t *testing.T) {
	one := taken(t, anotherProcess(t), 20)
	other := taken(t, anotherProcess(t), 20)

	for _, port := range one {
		if slices.Contains(other, port) {
			t.Errorf("port %d was given to both", port)
		}

		if port >= 32768 {
			t.Errorf("port %d is among those a system gives out by itself", port)
		}
	}
}

// A run that has used up a block goes on in another one.
func TestPortsGoOnInAnotherBlock(t *testing.T) {
	blocks := anotherProcess(t)

	first := taken(t, blocks, 1)[0]
	blocks.next = blocks.end - 1

	if next := taken(t, blocks, 2); next[1]/blockLength == first/blockLength || len(blocks.held) != 2 {
		t.Errorf("behind the end of the block at %d come %v, out of %d block(s)", first, next, len(blocks.held))
	}
}

// A port somebody listens on already is passed over, on this machine's address or on
// every one, beside which Windows lets another listener stand.
func TestAPortSomebodyListensOnIsPassedOver(t *testing.T) {
	blocks := anotherProcess(t)

	for _, address := range []net.IP{net.IPv4(127, 0, 0, 1), nil} {
		next := taken(t, blocks, 1)[0] + 1

		listener, err := net.ListenTCP("tcp", &net.TCPAddr{IP: address, Port: next})
		if err != nil {
			t.Fatal(err)
		}

		if port := taken(t, blocks, 1)[0]; port == next {
			t.Errorf("port %d was given out although somebody listens on it at %v", port, listener.Addr())
		}

		_ = listener.Close()
	}
}

// The one port of the blocks that browsers refuse to open is passed over: an application on it
// answers, and no page of it ever loads.
func TestThePortNoBrowserOpensIsPassedOver(t *testing.T) {
	blocks := &portBlocks{next: 10080, end: 10100}

	if port := taken(t, blocks, 1)[0]; port == 10080 {
		t.Errorf("port %d was given out, which browsers refuse as one of another protocol's", port)
	}
}

// What is given out can be listened on, as the application does, on every address.
func TestFreePortIsFree(t *testing.T) {
	listener, err := net.ListenTCP("tcp", &net.TCPAddr{Port: FreePort(t)})
	if err != nil {
		t.Fatalf("the port given out cannot be listened on: %v", err)
	}

	_ = listener.Close()
}
