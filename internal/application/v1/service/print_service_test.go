package service_test

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/pdf"
)

var (
	red  = color.RGBA{R: 200, G: 30, B: 40, A: 255}
	blue = color.RGBA{R: 20, G: 60, B: 190, A: 255}
)

// colorOf is what a printed picture shows in its middle.
func colorOf(shown image.Image) color.Color {
	middle := shown.Bounds().Min.Add(shown.Bounds().Size().Div(2))

	return color.RGBAModel.Convert(shown.At(middle.X, middle.Y))
}

// aPicturedTicket is one whose first article shows a red picture twice, and between the
// two a file cut short on its way here.
func (p printing) aPicturedTicket(t *testing.T) *model.Ticket {
	t.Helper()

	ticket, err := p.tickets.CreateTicket(context.Background(), p.agent, command.CreateTicketCommand{
		Title: ptr("Beamer flackert"), QueueID: &p.desk.ID,
		ArticleContent: command.ArticleContent{
			BodyHTML: ptr(`<p>So: <img src="cid:red@page" width="120"> und <img src="cid:cut@page"> und <img src="cid:red@page" width="120"></p>`),
			Files: []command.AttachedFile{
				pictured("red.png", "red@page", string(aPicture(t, 1200, 800, red))), pictured("cut.png", "cut@page", pngSign),
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	return ticket
}

func TestAPrintSpeaksToWhoeverPrintsIt(t *testing.T) {
	p := newPrinting(t)
	ticket := p.open(t, p.agent, p.desk, "Beamer flackert")

	for name, each := range map[string]struct {
		asked, account, zone string
		language, printed    string
	}{
		"in the language of the page":              {"en", "de", "", "en", "Printed by Agnes Agent on 2026-12-28 12:00"},
		"or of the account":                        {"", "de", "", "de", "Gedruckt von Agnes Agent am 28.12.2026 12:00"},
		"where the page speaks one without words":  {"tlh", "de", "", "de", "Gedruckt von Agnes Agent am 28.12.2026 12:00"},
		"in English where neither says one":        {"", "", "", "en", "Printed by Agnes Agent on 2026-12-28 12:00"},
		"in the zone the account keeps its day in": {"en", "", "America/New_York", "en", "Printed by Agnes Agent on 2026-12-28 06:00"},
	} {
		user := *p.agentUser
		user.Language, user.Timezone = each.account, each.zone

		reader := *p.agent
		reader.User = &user

		printed, err := p.prints.Ticket(context.Background(), &reader, ticket.ID, each.asked)

		file := read(t, printed, err)
		if said := strings.Split(file.Text(), "\n")[1]; said != each.printed || file.Language != each.language {
			t.Errorf("%s: it says %q in %q, want %q in %q", name, said, file.Language, each.printed, each.language)
		}
	}
}

func TestAPrintNobodyIsSignedInForNamesNobody(t *testing.T) {
	p := newPrinting(t)
	ticket := p.open(t, p.agent, p.desk, "Beamer flackert")

	printed, err := p.prints.Ticket(context.Background(), &service.Principal{Permissions: model.AdminPermissions()}, ticket.ID, "en")
	if said := strings.Split(read(t, printed, err).Text(), "\n")[1]; said != "Printed on 2026-12-28 12:00" {
		t.Errorf("it says %q", said)
	}
}

func TestAPrintCallsATicketAsItsInstallationDoes(t *testing.T) {
	ctx := context.Background()
	p := newPrinting(t)
	ticket := p.open(t, p.agent, p.desk, "Beamer flackert")

	p.is(t, model.ConfigTicketHook, "Case#")
	p.is(t, model.ConfigTicketHookDivider, ": ")

	printed, err := p.prints.Ticket(ctx, p.agent, ticket.ID, "en")

	file, name := read(t, printed, err), "Case#: "+ticket.Number
	if file.Title != name+" – Beamer flackert" || !slices.Contains(strings.Split(file.Text(), "\n"), name) {
		t.Errorf("it is called %q and says %q", file.Title, file.Text())
	}
}

func TestEveryPageOfAPrintStandsUnderTheInstallationsLogo(t *testing.T) {
	ctx := context.Background()
	p := newPrinting(t)

	ticket, err := p.tickets.CreateTicket(ctx, p.agent, command.CreateTicketCommand{
		Title: ptr("Beamer flackert"), QueueID: &p.desk.ID, ArticleContent: command.ArticleContent{Body: ptr(strings.Repeat("line\n", 60))},
	})
	if err != nil {
		t.Fatal(err)
	}

	logo := func(in color.Color) string {
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(aPicture(t, 200, 100, in))
	}

	for name, each := range map[string]struct {
		branding model.Branding
		want     color.Color
	}{
		"as the bar draws it": {model.Branding{LogoDataURI: logo(blue), LogoBanner: logo(red)}, red},
		"as it was chosen":    {model.Branding{LogoDataURI: logo(blue)}, blue},
		// The mark is as high as it is wide, which the two are not.
		"or QubitDesk's": {model.Branding{}, nil},
	} {
		*p.logo = each.branding

		printed, err := p.prints.Ticket(ctx, p.agent, ticket.ID, "en")

		file := read(t, printed, err)
		if len(file.Pages) != 2 {
			t.Fatalf("%s: there are %d pages", name, len(file.Pages))
		}

		for i, page := range file.Pages {
			if len(page.Pictures) != 1 {
				t.Fatalf("%s: page %d shows %d pictures", name, i+1, len(page.Pictures))
			}

			shown := page.Pictures[0].Shown
			if each.want == nil && shown.Bounds().Dx() != shown.Bounds().Dy() || each.want != nil && colorOf(shown) != each.want {
				t.Errorf("%s: page %d stands under one of %v showing %v", name, i+1, shown.Bounds(), colorOf(shown))
			}
		}
	}
}

// A picture shown twice is read once and kept in the file once, no larger than paper
// shows it, and one that is none leaves its words standing where it was to be.
func TestThePicturesOfATextArePrintedWhereItHasThem(t *testing.T) {
	p := newPrinting(t)
	ticket := p.aPicturedTicket(t)
	reads := 0

	printed, err := p.over(between{TicketService: p.tickets, reading: func() { reads++ }}).Ticket(context.Background(), p.agent, ticket.ID, "en")
	page := read(t, printed, err).Pages[0]

	if !strings.Contains(page.Text(), "\nSo:") || !strings.Contains(page.Text(), "und [cut.png] und") || strings.Contains(page.Text(), "red.png") {
		t.Errorf("it says %q", page.Text())
	}

	// The last picture is the mark over the page.
	if len(page.Pictures) != 3 {
		t.Fatalf("it shows %d pictures", len(page.Pictures))
	}

	for i, one := range page.Pictures[:2] {
		if size := one.Shown.Bounds().Size(); one.Wide != 90 || one.High != 60 || size != image.Pt(375, 250) || colorOf(one.Shown) != red {
			t.Errorf("picture %d stands %v wide and %v high, showing %v in %v points", i+1, one.Wide, one.High, colorOf(one.Shown), size)
		}
	}

	if kept := bytes.Count(printed, []byte("/Subtype/Image")); reads != 2 || kept != 2 {
		t.Errorf("%d files are read and %d pictures kept, want both of the text's read and one of them kept beside the mark", reads, kept)
	}
}

// Nothing is printed of what could not be read whole: a print that lacks something
// without a word is a record that is wrong.
func TestAPrintOfWhatCannotBeReadIsNone(t *testing.T) {
	ctx := context.Background()
	p := newPrinting(t)
	ticket := p.aPicturedTicket(t)

	for _, what := range []string{"articles", "files", "file", "minutes"} {
		printed, err := p.over(between{TicketService: p.tickets, fails: what}).Ticket(ctx, p.agent, ticket.ID, "en")
		if !errors.Is(err, errBroken) || printed != nil {
			t.Errorf("without its %s %d bytes are printed, %v", what, len(printed), err)
		}
	}

	stopped, stop := context.WithCancel(ctx)
	stop()

	plain := p.open(t, p.agent, p.desk, "Beamer flackert")
	if printed, err := p.prints.Ticket(stopped, p.agent, plain.ID, "en"); !errors.Is(err, context.Canceled) || printed != nil {
		t.Errorf("for whoever has gone %d bytes are printed, %v", len(printed), err)
	}
}

// noticed is a context that says when somebody begins to wait for its end.
type noticed struct {
	context.Context

	waits chan struct{}
}

func (n noticed) Done() <-chan struct{} {
	n.waits <- struct{}{}

	return n.Context.Done()
}

// awaited is what comes next, or the case fails saying what did not happen.
func awaited[T any](t *testing.T, from <-chan T, otherwise string) T {
	t.Helper()

	select {
	case came := <-from:
		return came
	case <-time.After(30 * time.Second):
		t.Fatal(otherwise)

		return *new(T)
	}
}

// The largest picture takes more than two hundred megabytes while it is read, so that
// they are read one at a time however many people print at once - and whoever goes while
// they wait their turn waits no longer.
func TestPicturesAreReadOneAtATime(t *testing.T) {
	p := newPrinting(t)
	ticket := p.aPicturedTicket(t)

	reading, goOn := make(chan struct{}), make(chan struct{})
	prints := p.over(between{TicketService: p.tickets, reading: func() {
		reading <- struct{}{}
		<-goOn
	}})

	begun := func(ctx context.Context) <-chan error {
		done := make(chan error, 1)

		go func() {
			_, err := prints.Ticket(ctx, p.agent, ticket.ID, "en")
			done <- err
		}()

		return done
	}

	first := begun(context.Background())
	awaited(t, reading, "the first reads no picture")

	left, leave := context.WithCancel(context.Background())
	waits := make(chan struct{})
	second := begun(noticed{left, waits})
	awaited(t, waits, "whoever waits for their turn does not hear that they have gone")

	select {
	case <-reading:
		t.Fatal("a second picture is read beside the first")
	case <-time.After(100 * time.Millisecond):
	}

	leave()

	if err := awaited(t, second, "whoever has gone waits on"); !errors.Is(err, context.Canceled) {
		t.Errorf("whoever went is answered %v", err)
	}

	// The first reads its two files, and leaves the next their turn.
	goOn <- struct{}{}
	awaited(t, reading, "the first does not get a turn for its second picture")
	goOn <- struct{}{}

	if err := awaited(t, first, "the first does not end"); err != nil {
		t.Errorf("the first is answered %v", err)
	}

	third := begun(context.Background())
	awaited(t, reading, "nobody reads a picture after the first")
	close(goOn)
	awaited(t, reading, "the third does not get a turn for its second picture")

	if err := awaited(t, third, "the third does not end"); err != nil {
		t.Errorf("the third is answered %v", err)
	}
}

// The papers an installation chooses among are those a print can be set on, and A4 the
// one it is set on until somebody chooses.
func TestAPrintIsSetOnThePaperTheInstallationChose(t *testing.T) {
	p := newPrinting(t)
	ticket := p.open(t, p.agent, p.desk, "Beamer flackert")

	option, _ := model.ConfigOptionNamed(model.ConfigPDFPageSize)
	if !slices.Equal(option.Choices, pdf.Papers()) {
		t.Errorf("the papers offered are %q, and there are %q", option.Choices, pdf.Papers())
	}

	for _, chosen := range append([]string{""}, option.Choices...) {
		if chosen != "" {
			p.is(t, model.ConfigPDFPageSize, chosen)
		}

		printed, err := p.prints.Ticket(context.Background(), p.agent, ticket.ID, "en")

		page, want := read(t, printed, err).Pages[0], pdf.PaperCalled(cmp.Or(chosen, "A4"))
		if math.Abs(page.Wide-want.Wide) > 0.01 || math.Abs(page.High-want.High) > 0.01 {
			t.Errorf("on %q it is %v by %v points, want %v by %v", chosen, page.Wide, page.High, want.Wide, want.High)
		}
	}
}

func TestAPrintEndsAtTheLastPageAllowedAndSaysSo(t *testing.T) {
	ctx := context.Background()
	p := newPrinting(t)
	ticket := p.open(t, p.agent, p.desk, "Beamer flackert")
	reads := 0

	for _, content := range []command.ArticleContent{
		{Body: ptr(strings.Repeat("line\n", 6000))},
		{BodyHTML: ptr(`<img src="cid:red@page">`), Files: []command.AttachedFile{pictured("red.png", "red@page", pngSign)}},
	} {
		if _, err := p.tickets.AddArticle(ctx, p.agent, ticket.ID, command.AddArticleCommand{ArticleContent: content}); err != nil {
			t.Fatal(err)
		}
	}

	prints := p.over(between{TicketService: p.tickets, reading: func() { reads++ }})

	for _, pages := range []int{100, 1, 7} {
		if pages != 100 {
			p.is(t, model.ConfigPDFMaxPages, float64(pages))
		}

		printed, err := prints.Ticket(ctx, p.agent, ticket.ID, "en")

		file, end := read(t, printed, err), fmt.Sprintf("\nPage %d of %[1]d\nNothing is printed past page %[1]d.", pages)
		if len(file.Pages) != pages || !strings.HasSuffix(file.Text(), end) || strings.Count(file.Text(), "Nothing is printed") != 1 {
			t.Errorf("%d pages end with %q", len(file.Pages), file.Pages[len(file.Pages)-1].Text())
		}
	}

	if reads != 0 {
		t.Error("a picture is read for a page that is not printed")
	}
}
