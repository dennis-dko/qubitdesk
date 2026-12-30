package web_test

import (
	"strings"
	"testing"
)

// The small "delete" in a table row is a text button, not a filled one.
//
// button.link sets no background and the solid danger rule sets a red one at the
// same specificity, so source order decided it - and the solid rule came second.
// Every row's delete button turned into a red rectangle with red text in it: a
// coloured block with an invisible label, which is what a screenshot showed.
func TestTheSolidDangerButtonSparesTextButtons(t *testing.T) {
	css := asset(t, "/app.css")

	if !strings.Contains(css, "button.danger:not(.link)") {
		t.Error("the solid danger rule applies to .link buttons too, which paints the " +
			"row actions red on red")
	}

	// And the text-button rule is still there to colour them.
	if !strings.Contains(css, "button.link.danger") {
		t.Error("nothing colours the text of a destructive row action")
	}
}

// Selecting several rows to delete is derived from the rows themselves: the
// checkbox appears where a delete button already does, so the two cannot come to
// disagree about who may delete what.
//
// That only holds while every table asks deleteButton() for its delete button. A
// hand-rolled one looks identical on screen and is invisible to the column, so
// that table would quietly be the one without bulk deletion - and nobody would
// notice until they went looking for it.
func TestEveryRowDeletionGoesThroughTheSharedButton(t *testing.T) {
	js := pageScript(t)

	const built = "class: 'link danger'"

	if got := strings.Count(js, built); got != 1 {
		t.Errorf("%d places build a destructive row button by hand, want 1 (deleteButton); "+
			"a table that builds its own gets no checkbox column, because the column is "+
			"derived from the buttons", got)
	}

	// The derivation itself, in both directions: the button records what it would
	// delete, and the column reads it back.
	for _, needed := range []string{"button.deletes = { label, path, message, after, things }",
		"$$('button.danger', row).find((button) => button.deletes)?.deletes", "box.picks = picks"} {
		if !strings.Contains(js, needed) {
			t.Errorf("app.js no longer contains %q, so the checkbox column and the delete "+
				"buttons are no longer the same decision", needed)
		}
	}

	// And each says what its rows are, so a batch of them is reported as what it
	// was - "Templates deleted: 3" - rather than as rows. The one row builder that
	// serves several tables - the ticket states, priorities and types - names the
	// entry by the key its table carries. An asset's line has no such button, and neither
	// has a change's: ticking it takes its deletion where the reader may change it, and
	// says so itself.
	calls := strings.Count(js, "deleteButton({") - strings.Count(js, "function deleteButton({")
	ticked := strings.Count(js, "canChangeAsset(item) ? { path: ") + strings.Count(js, "can('changes:write') ? { path: ")
	named := strings.Count(js, "things: THINGS.") + strings.Count(js, "things: THINGS[")

	if ticked != 2 || calls+ticked != named {
		t.Errorf("%d tables ask deleteButton() for their delete button, %d say themselves what deleting a ticked row takes "+
			"and %d say what their rows are; one without things reports a batch deletion as rows", calls, ticked, named)
	}
}
