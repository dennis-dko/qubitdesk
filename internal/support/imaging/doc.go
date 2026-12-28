// Package imaging makes the copies of a logo the bar draws, draws QubitDesk's own
// mark as pixels, makes pictures ready for paper, and says which files are pictures.
//
// A logo is uploaded once, a few thousand pixels across, and drawn at the left
// of the bar at a fraction of that. Handing every visitor the original is what
// the copies exist to stop: they are cut to the part chosen for the bar and
// scaled to the size it draws, once, when the logo is saved.
//
// The mark is the other half, and no logo ever stands in for it. The installed
// app's icons, the executable's and the favicon.ico a browser asks for by name
// are pictures rather than the SVG the page draws the mark from - so they are
// drawn here, from favicon.svg's own figures.
//
// On paper a picture is what a browser shows of it, however its file says it: a
// photograph the right way up, one that can be seen through on white, and no more of
// it than paper shows. What it is read into is bounded before it is read, because a
// file of a few kilobytes can hold a picture of a hundred megabytes.
//
// Which files are pictures is asked wherever one is shown or stands in a text, and
// has to be answered alike: what one place took for a picture and another did not
// would be a hole in a text.
package imaging
