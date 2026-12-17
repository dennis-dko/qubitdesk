package test

import (
	"path/filepath"
	"strings"
	"testing"
)

// The image keeps what it writes for good on its volume.
//
// A container is replaced at every update, and only what lies on its volume
// survives that: the database it bakes a path for already did, and the backups
// went to /app/backups, in the container's own layer, so a bare `docker run`
// lost every backup with the container it replaced - found on the day one is
// needed. Each of these is a variable the image sets, and each has to name a
// place under the volume it declares.
func TestTheImageKeepsWhatItWritesOnItsVolume(t *testing.T) {
	dockerfile := read(t, filepath.Join("..", "Dockerfile"))

	volume := ""
	env := map[string]string{}

	for _, line := range strings.Split(strings.ReplaceAll(dockerfile, "\\\n", " "), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}

		switch fields[0] {
		case "VOLUME":
			volume = strings.Trim(fields[1], `[]"`)
		case "ENV":
			for _, assignment := range fields[1:] {
				if key, value, ok := strings.Cut(assignment, "="); ok {
					env[key] = value
				}
			}
		}
	}

	if volume == "" {
		t.Fatal("the Dockerfile declares no volume, so nothing it writes outlives a container")
	}

	for _, key := range []string{"DB_NAME", "BACKUP_DIR"} {
		value, set := env[key]

		switch {
		case !set:
			t.Errorf("the image sets no %s, so it is kept wherever the working directory puts it - "+
				"inside the container, gone at the next update", key)
		case value != volume && !strings.HasPrefix(value, volume+"/"):
			t.Errorf("the image keeps %s at %s, outside its volume %s", key, value, volume)
		}
	}
}
