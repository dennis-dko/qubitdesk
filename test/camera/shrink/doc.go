// Command shrink makes the Android camera's pictures half a telephone wide: 540
// pixels, in their own proportions. The README shows them at a quarter of its
// width, and the room behind the scanner is a large PNG at full size.
//
// The camera photographs the emulator at the size it started with rather than
// one set with wm size, because uiautomator then reads the screen with the bars
// of the size the device started with: everything in the last part of the
// screen - the connect button once a code had filled the form, and the web
// interface's dock - had no bounds for it, while the picture showed it plainly.
//
//	go run ./test/camera/shrink doc/image/app-*.png
package main
