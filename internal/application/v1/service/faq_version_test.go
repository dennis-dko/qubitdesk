package service_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/common"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
)

// A change made to an article as it was before another change is refused, whichever part of it
// that one was; sent with no version, or with the one the article has by now, it is made.
func TestAChangeMadeToAnOlderVersionOfAnArticleIsRefused(t *testing.T) {
	ctx := context.Background()
	k := newKnowledge(t)
	printers, scanners := k.category(t, "Printers", nil), k.category(t, "Scanners", nil)
	valid, retired, withdrawn := model.ValidityValid, model.ValidityInvalid, model.ValidityInvalidForNow

	for part, meanwhile := range map[string]command.FAQArticleCommand{
		"the category":       {CategoryID: &scanners.ID},
		"the title":          {Title: ptr("Toner smudges")},
		"the text":           {Body: ptr("Clean the roller.")},
		"the formatting":     {BodyHTML: ptr("<p><strong>Shake</strong> it.</p>")},
		"the keywords":       {Keywords: ptr("toner")},
		"who may read it":    {Visibility: ptr("external")},
		"the language":       {Language: ptr("de")},
		"that it is retired": {Validity: &valid},
		"how it is retired":  {Validity: &withdrawn},
	} {
		article := k.article(t, command.FAQArticleCommand{
			CategoryID: &printers.ID, Title: ptr("Toner"), Body: ptr("Shake it."), Language: ptr("en"), Validity: &retired})
		opened := common.FAQArticleVersion(article)

		meanwhile.Version = opened
		if _, err := k.faq.UpdateArticle(ctx, k.writer, article.ID, meanwhile); err != nil {
			t.Fatalf("change %s: %v", part, err)
		}

		mine := command.FAQArticleCommand{Title: ptr("Toner on paper"), Version: opened}
		if _, err := k.faq.UpdateArticle(ctx, k.writer, article.ID, mine); !hasCode(err, "changedMeanwhile") {
			t.Errorf("once %s was changed, a change of what it was before answered %v, want changedMeanwhile", part, err)
		}

		mine.Version = ""
		changed, err := k.faq.UpdateArticle(ctx, k.writer, article.ID, mine)
		if err != nil || changed.Title != "Toner on paper" {
			t.Errorf("the same change sent with no version answered %+v, %v", changed, err)
		}
	}
}

// heldArticleReads holds every read of an article until a second one has come or a moment has
// passed; see heldRoleReads.
type heldArticleReads struct {
	repository.FAQArticleRepository

	reads atomic.Int32
	both  chan struct{}
}

func (r *heldArticleReads) GetByID(ctx context.Context, id uint) (*model.FAQArticle, error) {
	article, err := r.FAQArticleRepository.GetByID(ctx, id)

	if r.reads.Add(1) == 2 {
		close(r.both)
	}

	select {
	case <-r.both:
	case <-time.After(300 * time.Millisecond):
	}

	return article, err
}

// Two changes at once of one version of an article: one is made and the other refused.
func TestTwoChangesAtOnceOfOneVersionOfAnArticleMakeOne(t *testing.T) {
	ctx := context.Background()
	stored := memory.NewFAQRepository()

	category, err := stored.Categories().Save(ctx, &model.FAQCategory{Name: "Printers", Valid: true})
	if err != nil {
		t.Fatal(err)
	}

	article, err := stored.Articles().Save(ctx, &model.FAQArticle{CategoryID: category.ID, Title: "Toner", Body: "Shake it.", Valid: true})
	if err != nil {
		t.Fatal(err)
	}

	faq := service.NewFAQApplicationService(stored.Categories(),
		&heldArticleReads{FAQArticleRepository: stored.Articles(), both: make(chan struct{})}, memory.NewUserRepository())
	opened := common.FAQArticleVersion(article)

	var turn atomic.Int32

	refused := 0

	for _, err := range atOnce(func() error {
		title := "First"
		if turn.Add(1) == 2 {
			title = "Second"
		}

		_, err := faq.UpdateArticle(ctx, nil, article.ID, command.FAQArticleCommand{Title: &title, Version: opened})

		return err
	}) {
		switch {
		case err == nil:
		case hasCode(err, "changedMeanwhile"):
			refused++
		default:
			t.Errorf("a change failed for another reason: %v", err)
		}
	}

	if refused != 1 {
		t.Errorf("two changes of one version at once: %d refused, want one", refused)
	}
}
