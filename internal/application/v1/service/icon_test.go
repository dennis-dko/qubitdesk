package service_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
)

// iconHolder is an entry that has an icon: made with one, and changed to
// another, each through the service that keeps the entry.
type iconHolder struct {
	name   string
	made   func(ctx context.Context, icon *model.Icon) (uint, model.Icon, error)
	change func(ctx context.Context, id uint, icon *model.Icon) (model.Icon, error)
}

func iconHolders(t *testing.T) []iconHolder {
	t.Helper()

	catalog := newCatalogFixture().catalog
	queues := newQueueFixture(t).queues
	faq := newKnowledge(t).faq
	general := service.NewGeneralCatalogApplicationService(memory.NewGeneralCatalogRepository())

	return []iconHolder{
		{"a state", func(ctx context.Context, icon *model.Icon) (uint, model.Icon, error) {
			made, err := catalog.CreateState(ctx, command.TicketStateCommand{
				Name: ptr("parked"), Type: ptr(string(model.StateTypeOpen)), Icon: icon})
			if err != nil {
				return 0, model.Icon{}, err
			}

			return made.ID, made.Icon, nil
		}, func(ctx context.Context, id uint, icon *model.Icon) (model.Icon, error) {
			changed, err := catalog.UpdateState(ctx, id, command.TicketStateCommand{Icon: icon})
			if err != nil {
				return model.Icon{}, err
			}

			return changed.Icon, nil
		}},
		{"a priority", func(ctx context.Context, icon *model.Icon) (uint, model.Icon, error) {
			made, err := catalog.CreatePriority(ctx, command.TicketPriorityCommand{Name: ptr("whenever"), Level: ptr(6), Icon: icon})
			if err != nil {
				return 0, model.Icon{}, err
			}

			return made.ID, made.Icon, nil
		}, func(ctx context.Context, id uint, icon *model.Icon) (model.Icon, error) {
			changed, err := catalog.UpdatePriority(ctx, id, command.TicketPriorityCommand{Icon: icon})
			if err != nil {
				return model.Icon{}, err
			}

			return changed.Icon, nil
		}},
		{"a type", func(ctx context.Context, icon *model.Icon) (uint, model.Icon, error) {
			made, err := catalog.CreateType(ctx, command.TicketTypeCommand{Name: ptr("Complaint"), Icon: icon})
			if err != nil {
				return 0, model.Icon{}, err
			}

			return made.ID, made.Icon, nil
		}, func(ctx context.Context, id uint, icon *model.Icon) (model.Icon, error) {
			changed, err := catalog.UpdateType(ctx, id, command.TicketTypeCommand{Icon: icon})
			if err != nil {
				return model.Icon{}, err
			}

			return changed.Icon, nil
		}},
		{"a queue", func(ctx context.Context, icon *model.Icon) (uint, model.Icon, error) {
			made, err := queues.CreateQueue(ctx, command.QueueCommand{Name: ptr("Night desk"), Icon: icon})
			if err != nil {
				return 0, model.Icon{}, err
			}

			return made.ID, made.Icon, nil
		}, func(ctx context.Context, id uint, icon *model.Icon) (model.Icon, error) {
			changed, err := queues.UpdateQueue(ctx, id, command.QueueCommand{Icon: icon})
			if err != nil {
				return model.Icon{}, err
			}

			return changed.Icon, nil
		}},
		{"a category", func(ctx context.Context, icon *model.Icon) (uint, model.Icon, error) {
			made, err := faq.CreateCategory(ctx, command.FAQCategoryCommand{Name: ptr("Printers"), Icon: icon})
			if err != nil {
				return 0, model.Icon{}, err
			}

			return made.ID, made.Icon, nil
		}, func(ctx context.Context, id uint, icon *model.Icon) (model.Icon, error) {
			changed, err := faq.UpdateCategory(ctx, id, command.FAQCategoryCommand{Icon: icon})
			if err != nil {
				return model.Icon{}, err
			}

			return changed.Icon, nil
		}},
		{"a catalog value", func(ctx context.Context, icon *model.Icon) (uint, model.Icon, error) {
			made, err := general.Create(ctx, command.CatalogItemCommand{Class: ptr("Colours"), Name: ptr("red"), Icon: icon})
			if err != nil {
				return 0, model.Icon{}, err
			}

			return made.ID, made.Icon, nil
		}, func(ctx context.Context, id uint, icon *model.Icon) (model.Icon, error) {
			changed, err := general.Update(ctx, id, command.CatalogItemCommand{Icon: icon})
			if err != nil {
				return model.Icon{}, err
			}

			return changed.Icon, nil
		}},
	}
}

// drawnPicture is a picture of this size, in the format named.
func drawnPicture(t *testing.T, format string, width, height int) string {
	t.Helper()

	drawn := image.NewRGBA(image.Rect(0, 0, width, height))
	for x := range width {
		for y := range height {
			drawn.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 120, A: 255})
		}
	}

	var out bytes.Buffer

	if format == "jpeg" {
		if err := jpeg.Encode(&out, drawn, nil); err != nil {
			t.Fatal(err)
		}
	} else if err := png.Encode(&out, drawn); err != nil {
		t.Fatal(err)
	}

	return "data:image/" + format + ";base64," + base64.StdEncoding.EncodeToString(out.Bytes())
}

// sizeOf is the size of a picture kept as an icon.
func sizeOf(t *testing.T, picture string) (width, height int) {
	t.Helper()

	_, encoded, _ := strings.Cut(picture, ",")

	body, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("the picture kept is no data URI: %v", err)
	}

	config, _, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("the picture kept cannot be read: %v", err)
	}

	return config.Width, config.Height
}

// Every entry that has an icon takes one as it is made and as it is changed,
// keeps it through a change that says nothing about it, and loses it when a
// change says so.
func TestEveryEntryIsDrawnAsItIsTold(t *testing.T) {
	ctx := context.Background()

	for _, holder := range iconHolders(t) {
		t.Run(holder.name, func(t *testing.T) {
			first, second := model.Icon{Name: "clock", Tone: "violet"}, model.Icon{Name: "flag"}

			id, icon, err := holder.made(ctx, &first)
			if err != nil || icon != first {
				t.Fatalf("made with %+v: %v, want %+v", icon, err, first)
			}

			if icon, err = holder.change(ctx, id, nil); err != nil || icon != first {
				t.Errorf("a change that says nothing about the icon left %+v: %v", icon, err)
			}

			if icon, err = holder.change(ctx, id, &second); err != nil || icon != second {
				t.Errorf("changed to %+v: %v, want %+v", icon, err, second)
			}

			if icon, err = holder.change(ctx, id, &model.Icon{}); err != nil || icon != (model.Icon{}) {
				t.Errorf("taken away, the icon is %+v: %v", icon, err)
			}

			_, err = holder.change(ctx, id, &model.Icon{Name: "dragon"})
			invalidFields(t, err, "icon")
		})
	}
}

// A picture is kept as pixels no larger than an icon needs, whatever was sent,
// because it comes with every list its entry is in. One that comes back as it
// was read is left as it is: a form sends what it shows, and a JPEG written out
// again with every save of another field would be a little worse each time.
func TestAPictureIsKeptAsAnIconOnce(t *testing.T) {
	ctx := context.Background()

	for _, holder := range iconHolders(t) {
		t.Run(holder.name, func(t *testing.T) {
			id, icon, err := holder.made(ctx, &model.Icon{Picture: drawnPicture(t, "jpeg", 600, 300)})
			if err != nil {
				t.Fatal(err)
			}

			if width, height := sizeOf(t, icon.Picture); width != model.IconSize || height != model.IconSize/2 {
				t.Errorf("kept at %d by %d, want %d by %d", width, height, model.IconSize, model.IconSize/2)
			}

			again, err := holder.change(ctx, id, &icon)
			if err != nil || again != icon {
				t.Errorf("the picture sent back as it was read was written out again: %v", err)
			}
		})
	}
}

// What is no picture is refused as a profile picture is, before anything of it
// is decoded.
func TestAnIconRefusesWhatIsNoPicture(t *testing.T) {
	ctx := context.Background()
	catalog := newCatalogFixture().catalog

	for code, picture := range map[string]string{
		"pictureNotRaster":     "data:image/svg+xml;base64,PHN2Zy8+",
		"pictureTooLarge":      "data:image/png;base64," + strings.Repeat("A", 1<<20),
		"pictureTooManyPixels": drawnPicture(t, "png", 5000, 4000),
	} {
		_, err := catalog.CreateType(ctx, command.TicketTypeCommand{Name: ptr("Complaint"), Icon: &model.Icon{Picture: picture}})
		_ = refusal(t, err, code)
	}
}

// A shipped value stays as it shipped but for its icon, which the code finds
// nothing by - so an installation can draw all its values in one hand. Anything
// said beside the icon is refused with it.
func TestAShippedValueTakesAnIconAndNothingElse(t *testing.T) {
	ctx := context.Background()
	f := newCatalogFixture()
	icon := model.Icon{Name: "star", Tone: "yellow"}

	state, _ := f.states.Save(ctx, &model.TicketState{
		Name: model.StateMerged, Type: model.StateTypeMerged, Valid: true, IsSystem: true,
	})
	priority, _ := f.priorities.Save(ctx, &model.TicketPriority{Name: model.PriorityNormal, Level: 3, Valid: true, IsSystem: true})
	kind, _ := f.types.Save(ctx, &model.TicketType{Name: model.TypeUnclassified, Valid: true, IsSystem: true})

	if changed, err := f.catalog.UpdateState(ctx, state.ID, command.TicketStateCommand{Icon: &icon}); err != nil || changed.Icon != icon {
		t.Errorf("the state is %+v: %v", changed, err)
	}

	if changed, err := f.catalog.UpdatePriority(ctx, priority.ID, command.TicketPriorityCommand{Icon: &icon}); err != nil ||
		changed.Icon != icon {
		t.Errorf("the priority is %+v: %v", changed, err)
	}

	if changed, err := f.catalog.UpdateType(ctx, kind.ID, command.TicketTypeCommand{Icon: &icon}); err != nil || changed.Icon != icon {
		t.Errorf("the type is %+v: %v", changed, err)
	}

	_, err := f.catalog.UpdateState(ctx, state.ID, command.TicketStateCommand{Icon: &model.Icon{}, Name: ptr("joined")})
	_ = refusal(t, err, "stateShipped")

	_, err = f.catalog.UpdatePriority(ctx, priority.ID, command.TicketPriorityCommand{Icon: &model.Icon{}, Level: ptr(4)})
	_ = refusal(t, err, "priorityShipped")

	_, err = f.catalog.UpdateType(ctx, kind.ID, command.TicketTypeCommand{Icon: &model.Icon{}, Valid: ptr(false)})
	_ = refusal(t, err, "typeShipped")

	if kept, _ := f.states.GetByID(ctx, state.ID); kept.Icon != icon || kept.Name != model.StateMerged {
		t.Errorf("a refused change was stored anyway: %+v", kept)
	}
}
