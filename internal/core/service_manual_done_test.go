package core_test

import (
	"testing"

	"github.com/CptPhenomeno/kb/internal/core"
)

// manual switches the harness service to auto_move_to_done = false.
func (h *harness) manual() { h.svc.ManualDone = true }

func TestManualDoneMovesStoryToReviewWhenAllTasksDone(t *testing.T) {
	h := newHarness(t)
	h.manual()
	story := h.add("@dev", core.TypeStory, "s", "", withStatus(core.StatusTodo))
	a := h.add("@dev", core.TypeTask, "a", story.ID, withStatus(core.StatusTodo))
	b := h.add("@dev", core.TypeTask, "b", story.ID, withStatus(core.StatusTodo))
	for _, id := range []string{a.ID, b.ID} {
		h.mustMove("@dev", id, core.StatusDoing)
		h.mustMove("@dev", id, core.StatusReview)
		h.mustMove("@dev", id, core.StatusDone)
	}
	assertStatus(t, h, story.ID, core.StatusReview)
}

func TestManualDoneNeverTakesParentToDone(t *testing.T) {
	h := newHarness(t)
	h.manual()
	story := h.add("@dev", core.TypeStory, "s", "", withStatus(core.StatusTodo))
	h.add("@dev", core.TypeTask, "t", story.ID, withStatus(core.StatusDone))
	assertStatus(t, h, story.ID, core.StatusReview)
}

func TestManualDoneStopsAtDoingWhenOwnTestsBlockReview(t *testing.T) {
	h := newHarness(t)
	h.manual()
	task := h.add("@dev", core.TypeTask, "t", "", withStatus(core.StatusTodo), withTests("x"))
	h.add("@dev", core.TypeSubtask, "st", task.ID, withStatus(core.StatusDone))
	assertStatus(t, h, task.ID, core.StatusDoing)
	if _, err := h.svc.SetTestState(ctx, "@dev", task.ID, "1", core.TestPassing, 0); err != nil {
		t.Fatal(err)
	}
	assertStatus(t, h, task.ID, core.StatusReview)
}

func TestManualDoneAdvancesStoryWhenCriterionChecked(t *testing.T) {
	h := newHarness(t)
	h.manual()
	story := h.add("@dev", core.TypeStory, "s", "", withStatus(core.StatusTodo), withCriteria("a"))
	h.add("@dev", core.TypeTask, "t", story.ID, withStatus(core.StatusDone))
	if _, err := h.svc.SetCriterion(ctx, "@dev", story.ID, 1, true, 0); err != nil {
		t.Fatal(err)
	}
	assertStatus(t, h, story.ID, core.StatusReview)
}

func TestFailingTestRegressesReviewTaskToDoingWithCapDone(t *testing.T) {
	h := newHarness(t)
	task := h.add("@dev", core.TypeTask, "t", "", withStatus(core.StatusTodo), withTests("x"))
	h.add("@dev", core.TypeSubtask, "st", task.ID, withStatus(core.StatusDone))
	if _, err := h.svc.SetTestState(ctx, "@dev", task.ID, "1", core.TestPassing, 0); err != nil {
		t.Fatal(err)
	}
	assertStatus(t, h, task.ID, core.StatusDone)
	h.forceStatus(task.ID, core.StatusReview)
	if _, err := h.svc.SetTestState(ctx, "@dev", task.ID, "1", core.TestFailing, 0); err != nil {
		t.Fatal(err)
	}
	assertStatus(t, h, task.ID, core.StatusDoing)
}

const importAdvancePlan = `
spec: SPEC.md
status: todo
items:
  - ref: s
    type: story
    title: Story
    children:
      - ref: t
        type: task
        title: Task
        status: doing
`

func TestManualDoneAdvancesParentsToDoingAfterImport(t *testing.T) {
	for _, update := range []bool{false, true} {
		h := newHarness(t)
		h.manual()
		h.mustImport(importAdvancePlan, core.ImportOptions{})
		if update {
			h.mustImport(importAdvancePlan, core.ImportOptions{Update: true})
		}
		s, err := h.svc.GetByRef(ctx, "s")
		if err != nil {
			t.Fatal(err)
		}
		assertStatus(t, h, s.ID, core.StatusDoing)
	}
}

func TestAdvanceOnImportAdvancesParent(t *testing.T) {
	h := newHarness(t)
	h.mustImport(importAdvancePlan, core.ImportOptions{})
	s, err := h.svc.GetByRef(ctx, "s")
	if err != nil {
		t.Fatal(err)
	}
	assertStatus(t, h, s.ID, core.StatusDoing)
}

// doneStory builds, with advance on, a story whose single task is done, then
// turns the advance off.
func doneStory(t *testing.T) (*harness, *core.Item, *core.Item) {
	h := newHarness(t)
	story := h.add("@dev", core.TypeStory, "s", "")
	task := h.add("@dev", core.TypeTask, "t", story.ID, withStatus(core.StatusDone))
	assertStatus(t, h, story.ID, core.StatusDone)
	h.manual()
	return h, story, task
}

func TestManualDoneRegressesReviewStoryWhenTaskReturnsToDoing(t *testing.T) {
	h := newHarness(t)
	story := h.add("@dev", core.TypeStory, "s", "")
	task := h.add("@dev", core.TypeTask, "t", story.ID, withStatus(core.StatusReview))
	assertStatus(t, h, story.ID, core.StatusReview)
	h.manual()
	res := h.mustMove("@dev", task.ID, core.StatusDoing)
	assertStatus(t, h, story.ID, core.StatusDoing)
	if len(res.Derived) != 1 || res.Derived[0].ID != story.ID {
		t.Fatalf("derived = %v", res.Derived)
	}
}

func TestManualDoneRegressesAcrossSeveralLevels(t *testing.T) {
	h := newHarness(t)
	epic := h.add("@dev", core.TypeEpic, "e", "")
	story := h.add("@dev", core.TypeStory, "s", epic.ID)
	task := h.add("@dev", core.TypeTask, "t", story.ID, withStatus(core.StatusDone))
	assertStatus(t, h, epic.ID, core.StatusDone)
	h.manual()
	h.mustMove("@dev", task.ID, core.StatusDoing)
	assertStatus(t, h, story.ID, core.StatusDoing)
	assertStatus(t, h, epic.ID, core.StatusDoing)
}

func TestManualDoneRegressesAfterReparent(t *testing.T) {
	h, story, _ := doneStory(t)
	other := h.add("@dev", core.TypeStory, "o", "")
	open := h.add("@dev", core.TypeTask, "open", other.ID, withStatus(core.StatusTodo))
	if _, err := h.svc.Edit(ctx, "@dev", open.ID, core.Patch{Parent: &story.ID}, 0); err != nil {
		t.Fatal(err)
	}
	assertStatus(t, h, story.ID, core.StatusDoing)
}

func TestManualDoneRegressionWritesDerivedMovedEvents(t *testing.T) {
	h, story, task := doneStory(t)
	h.mustMove("@dev", task.ID, core.StatusDoing)
	ev := lastEvent(t, h, story.ID)
	if ev.Kind != core.EventMoved || ev.Data["derived"] != true || ev.Data["to"] != "doing" {
		t.Fatalf("event = %+v", ev)
	}
}

func TestManualDoneClaimAndReleaseStillMove(t *testing.T) {
	h := newHarness(t)
	h.manual()
	task := h.add("@dev", core.TypeTask, "t", "", withStatus(core.StatusTodo))
	got, err := h.svc.Claim(ctx, "agent-1", task.ID, 0)
	if err != nil || got.Status != core.StatusDoing {
		t.Fatalf("claim: %v %+v", err, got)
	}
	got, err = h.svc.Release(ctx, "agent-1", task.ID, 0)
	if err != nil || got.Status != core.StatusTodo {
		t.Fatalf("release: %v %+v", err, got)
	}
}
