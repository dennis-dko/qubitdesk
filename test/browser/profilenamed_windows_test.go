//go:build browser

package browser

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// TestWhatABrowserLeavesRunningIsEnded stands in a helper that would go on for a
// minute after its browser, and asks whether it is gone once it was waited for:
// one that is only waited for is still there when browserGone is over.
func TestWhatABrowserLeavesRunningIsEnded(t *testing.T) {
	t.Parallel()

	profile := filepath.Join(tempdir.New(t), "profile")

	helper := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
		"Start-Sleep -Seconds 60 # --user-data-dir="+profile)
	if err := helper.Start(); err != nil {
		t.Fatal(err)
	}

	for appeared := time.Now().Add(20 * time.Second); !processNames(profile); {
		if time.Now().After(appeared) {
			t.Fatal("the stand-in helper was never seen naming the profile")
		}

		time.Sleep(20 * time.Millisecond)
	}

	awaitTheLastProcessOf(profile)

	if processNames(profile) {
		t.Error("a helper that goes on after its browser is still running")
	}

	_ = helper.Process.Kill()
	_ = helper.Wait()
}

// awaitTheLastProcessOf ends whatever still names dir as its profile, and
// waits until it has gone.
//
// Ended rather than only waited for, as on Linux. A helper learns that its
// browser has gone when it next gets to run: usually within a second, and on a
// busy machine one took fifteen, longer than tempdir goes on trying. Nothing it
// would still write is wanted, and no other process carries this case's own
// directory on its command line.
func awaitTheLastProcessOf(dir string) {
	eachNaming(dir, func(id uint32, process windows.Handle) {
		if ending, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, id); err == nil {
			_ = windows.TerminateProcess(ending, 1)
			_ = windows.CloseHandle(ending)
		}

		_, _ = windows.WaitForSingleObject(process, uint32(browserGone.Milliseconds()))
	})
}

// processNames says whether a process running here names dir as its profile, as
// the browser does and every helper it starts.
func processNames(dir string) bool {
	named := false

	eachNaming(dir, func(uint32, windows.Handle) { named = true })

	return named
}

// eachNaming hands do every process naming dir as its profile, by its number and
// held open, so that no other is given that number while something is done to it.
//
// Held with the rights to ask it and to wait for it, and not to end it: a virus
// scanner looks at every process that is opened to be ended, and going through
// the 550 of one machine took 0.6 to 2.2 seconds that way, and ten under load,
// where this takes 0.05 - longer than a process looked for may be there at all.
func eachNaming(dir string, do func(id uint32, process windows.Handle)) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return
	}

	defer func() { _ = windows.CloseHandle(snapshot) }()

	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}

	// The longest command line there is, 32,767 characters, behind the few bytes
	// that say how long it is.
	line := make([]uint64, 8<<10+8)

	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		process, err := windows.OpenProcess(
			windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, entry.ProcessID)
		if err != nil {
			continue
		}

		// Chrome puts the value in quotes for its helpers and is started without.
		if strings.Contains(strings.ReplaceAll(commandLine(process, line), `"`, ""), "--user-data-dir="+dir) {
			do(entry.ProcessID, process)
		}

		_ = windows.CloseHandle(process)
	}
}

// commandLine is what process was started with, read into the space given.
//
// Asked of the process, because the snapshot names an executable and a parent
// and no command line.
func commandLine(process windows.Handle, into []uint64) string {
	var length uint32

	err := windows.NtQueryInformationProcess(process, windows.ProcessCommandLineInformation,
		unsafe.Pointer(&into[0]), uint32(len(into)*8), &length)
	if err != nil {
		return ""
	}

	return (*windows.NTUnicodeString)(unsafe.Pointer(&into[0])).String()
}

// writesLate is the command of a stand-in for a helper: one that names dir as
// its profile and writes into it a moment after it was started.
func writesLate(dir string) []string {
	return []string{
		"powershell", "-NoProfile", "-NonInteractive", "-Command",
		`Start-Sleep -Milliseconds 300; $dir = "` + dir + `"; ` +
			`$null = New-Item -ItemType Directory -Force "$dir\Default"; Set-Content "$dir\Default\late" late ` +
			`# --user-data-dir=` + dir,
	}
}
