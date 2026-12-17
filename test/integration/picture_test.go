//go:build integration

package integration

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"
)

// pictureOf is a PNG of the given size as a data URI, a gradient so that it
// compresses as a photograph does rather than to nothing.
func pictureOf(t *testing.T, width, height int) string {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, width, height))

	for y := range height {
		for x := range width {
			img.Set(x, y, color.RGBA{R: uint8(x * 255 / width), G: uint8(y * 255 / height), B: 120, A: 255})
		}
	}

	var out bytes.Buffer

	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}

	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(out.Bytes())
}

// sizeOf decodes a picture data URI and answers its size.
func sizeOf(t *testing.T, dataURI string) image.Point {
	t.Helper()

	_, encoded, found := strings.Cut(dataURI, ",")
	if !found || !strings.HasPrefix(dataURI, "data:image/png;base64,") {
		t.Fatalf("the kept picture is not a PNG data URI: %.60s", dataURI)
	}

	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}

	config, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}

	return image.Point{X: config.Width, Y: config.Height}
}

type pictureOnTheWire struct {
	Image   string `json:"image"`
	Version int64  `json:"version"`
}

// A picture is drawn from the copy of the part its owner chose.
//
// The maintainer asked on 2026-12-02 for the account's name on the bar to give
// way to a picture of the account's own choosing. What the bar draws is the part
// its owner chose, scaled to fit 192 pixels and written out again; what it was cut
// from is kept beside it, as TestAnotherPartOfAPictureCanBeChosenLater says. /me
// says which picture is in force, and taking it away leaves the initials.
func TestAPictureIsKeptAsTheCopyTheBarDraws(t *testing.T) {
	t.Parallel()

	_, _, worker := startWithWorker(t)

	var kept pictureOnTheWire

	worker.must(worker.api(http.MethodPut, "/me/picture", map[string]any{
		"image": pictureOf(t, 800, 600),
		"crop":  map[string]any{"x": 0.125, "y": 0, "w": 0.75, "h": 1},
	}), http.StatusOK).Data(t, &kept)

	if got := sizeOf(t, kept.Image); got.X != 192 || got.Y != 192 {
		t.Errorf("the kept picture is %dx%d, want the chosen square scaled to 192x192", got.X, got.Y)
	}

	var me struct {
		PictureVersion int64 `json:"pictureVersion"`
	}

	worker.must(worker.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)

	if me.PictureVersion == 0 || me.PictureVersion != kept.Version {
		t.Errorf("/me reports picture %d, want the one kept, %d", me.PictureVersion, kept.Version)
	}

	var read pictureOnTheWire

	worker.must(worker.api(http.MethodGet, "/me/picture", nil), http.StatusOK).Data(t, &read)

	if read.Image != kept.Image {
		t.Error("the picture read back is not the one kept")
	}

	worker.must(worker.api(http.MethodDelete, "/me/picture", nil), http.StatusOK, http.StatusNoContent)

	if r := worker.api(http.MethodGet, "/me/picture", nil); r.Status != http.StatusNotFound {
		t.Errorf("a picture taken away answered %d, want 404", r.Status)
	}

	worker.must(worker.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)

	if me.PictureVersion != 0 {
		t.Errorf("/me reports picture %d after it was taken away, want none", me.PictureVersion)
	}
}

// A picture is held to what a logo is held to: a PNG or a JPEG, of a bounded
// size, and of no more pixels than the scaler will take - because it is decoded
// on the server, from bytes somebody chose.
func TestAPictureIsHeldToWhatALogoIsHeldTo(t *testing.T) {
	t.Parallel()

	_, _, worker := startWithWorker(t)

	for _, tc := range []struct {
		name  string
		image string
		code  string
	}{
		{"a drawing", "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte("<svg/>")), "pictureNotRaster"},
		{"not an image at all", "a picture", "pictureNotRaster"},
		{"a file past the bound", "data:image/png;base64," + strings.Repeat("A", 1<<20), "pictureTooLarge"},
	} {
		r := worker.api(http.MethodPut, "/me/picture", map[string]any{"image": tc.image})

		if r.Status < 400 || codeOf(r) != tc.code {
			t.Errorf("%s was answered %d %s, want %s", tc.name, r.Status, codeOf(r), tc.code)
		}
	}
}

// An account's picture goes with the account, and is in what its owner is
// handed of it - the picture its part was cut from too, which is kept as well.
func TestAPictureGoesWithItsAccountAndIsInItsExport(t *testing.T) {
	t.Parallel()

	a, admin, worker := startWithWorker(t)

	worker.must(worker.api(http.MethodPut, "/me/picture", map[string]any{"image": pictureOf(t, 300, 300)}), http.StatusOK)

	exported := worker.api(http.MethodGet, "/me/export", nil)

	archive, err := zip.NewReader(bytes.NewReader(exported.Body), int64(len(exported.Body)))
	if err != nil {
		t.Fatalf("the export is not a ZIP: %v", err)
	}

	var picture []map[string]any

	for _, file := range archive.File {
		if file.Name != "picture.json" {
			continue
		}

		opened, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}

		content, _ := io.ReadAll(opened)
		_ = opened.Close()

		if err := json.Unmarshal(content, &picture); err != nil {
			t.Fatalf("picture.json is not a list of rows: %v", err)
		}
	}

	if len(picture) != 1 || !strings.HasPrefix(picture[0]["image"].(string), "data:image/png;base64,") {
		t.Fatalf("the export holds %d picture rows, want the one kept as it is drawn", len(picture))
	}

	if source, _ := picture[0]["source"].(string); !strings.HasPrefix(source, "data:image/png;base64,") {
		t.Errorf("the export holds no picture the part was cut from: %.40q", source)
	}

	if _, named := picture[0]["crop"]; !named {
		t.Error("the export does not say which part of the picture is shown")
	}

	var me struct {
		User userResponse `json:"user"`
	}

	worker.must(worker.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)
	admin.must(admin.api(http.MethodDelete, path("/users/", me.User.ID), nil), http.StatusOK, http.StatusNoContent)

	if left := a.Rows(t, "user_pictures", "user_id = ?", me.User.ID); left != 0 {
		t.Errorf("%d picture(s) outlived the account they belonged to", left)
	}
}

type pictureSourceOnTheWire struct {
	Image string `json:"image"`
	Crop  *struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
		W float64 `json:"w"`
		H float64 `json:"h"`
	} `json:"crop"`
}

// Another part of a picture can be chosen later, as another part of a logo can:
// the picture it was cut from is kept with the part chosen - no larger than 1,024
// pixels either way - and a second choice sends the part alone. Asked for by the
// maintainer on 2026-12-06: the profile picture was to have the options the logo
// has.
func TestAnotherPartOfAPictureCanBeChosenLater(t *testing.T) {
	t.Parallel()

	_, _, worker := startWithWorker(t)

	if r := worker.api(http.MethodGet, "/me/picture/source", nil); r.Status != http.StatusNotFound {
		t.Errorf("the picture to choose from, with none kept, answered %d, want 404", r.Status)
	}

	if r := worker.api(http.MethodPut, "/me/picture", map[string]any{
		"crop": map[string]any{"x": 0, "y": 0, "w": 0.5, "h": 1},
	}); r.Status != http.StatusNotFound {
		t.Errorf("another part of no picture at all answered %d, want 404", r.Status)
	}

	var first pictureOnTheWire

	worker.must(worker.api(http.MethodPut, "/me/picture", map[string]any{
		"image": pictureOf(t, 2000, 1000),
		"crop":  map[string]any{"x": 0.25, "y": 0, "w": 0.5, "h": 1},
	}), http.StatusOK).Data(t, &first)

	var source pictureSourceOnTheWire

	worker.must(worker.api(http.MethodGet, "/me/picture/source", nil), http.StatusOK).Data(t, &source)

	if got := sizeOf(t, source.Image); got.X != 1024 || got.Y != 512 {
		t.Errorf("the picture kept to choose from is %dx%d, want the 2000x1000 chosen at 1024x512", got.X, got.Y)
	}

	if source.Crop == nil || source.Crop.X != 0.25 || source.Crop.W != 0.5 || source.Crop.H != 1 {
		t.Errorf("the part kept is %+v, want the one chosen", source.Crop)
	}

	var second pictureOnTheWire

	worker.must(worker.api(http.MethodPut, "/me/picture", map[string]any{
		"crop": map[string]any{"x": 0, "y": 0, "w": 0.25, "h": 1},
	}), http.StatusOK).Data(t, &second)

	if got := sizeOf(t, second.Image); got.X != 96 || got.Y != 192 {
		t.Errorf("the copy of the second part is %dx%d, want its 256x512 fitted to 96x192", got.X, got.Y)
	}

	var again pictureSourceOnTheWire

	worker.must(worker.api(http.MethodGet, "/me/picture/source", nil), http.StatusOK).Data(t, &again)

	if again.Image != source.Image {
		t.Error("choosing another part changed the picture it is chosen from")
	}

	if again.Crop == nil || again.Crop.X != 0 || again.Crop.W != 0.25 {
		t.Errorf("after the second choice the part kept is %+v, want the second", again.Crop)
	}

	var read pictureOnTheWire

	worker.must(worker.api(http.MethodGet, "/me/picture", nil), http.StatusOK).Data(t, &read)

	if read.Image != second.Image {
		t.Error("the picture read back is not the copy of the second part")
	}
}
