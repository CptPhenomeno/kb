package core_test

import (
	"testing"

	"github.com/CptPhenomeno/kb/internal/core"
)

// With ManualDone no trigger takes a parent to done on its own (MTD-2).
// Regression and the cap itself are covered by propagate_cap_test.go and
// service_manual_done_test.go.

func TestManualDoneLastTaskDoneStopsStoryAndEpicAtReview(t *testing.T) {
	h := newHarness(t)
	h.manual()
	epic := h.add("@dev", core.TypeEpic, "e", "", withStatus(core.StatusTodo))
	story := h.add("@dev", core.TypeStory, "s", epic.ID, withStatus(core.StatusTodo))
	a := h.add("@dev", core.TypeTask, "a", story.ID, withStatus(core.StatusTodo))
	b := h.add("@dev", core.TypeTask, "b", story.ID, withStatus(core.StatusTodo))
	for _, id := range []string{a.ID, b.ID} {
		h.mustMove("@dev", id, core.StatusDoing)
		h.mustMove("@dev", id, core.StatusReview)
	}
	assertStatus(t, h, story.ID, core.StatusReview)
	h.mustMove("@dev", a.ID, core.StatusDone)
	assertStatus(t, h, story.ID, core.StatusReview)
	h.mustMove("@dev", b.ID, core.StatusDone)
	assertStatus(t, h, story.ID, core.StatusReview)
	assertStatus(t, h, epic.ID, core.StatusReview)
}

func TestManualDoneLastCriterionCheckedKeepsStoryInReview(t *testing.T) {
	h := newHarness(t)
	h.manual()
	story := h.add("@dev", core.TypeStory, "s", "", withStatus(core.StatusTodo), withCriteria("a", "b"))
	h.add("@dev", core.TypeTask, "t", story.ID, withStatus(core.StatusDone))
	assertStatus(t, h, story.ID, core.StatusReview)
	for _, n := range []int{1, 2} {
		if _, err := h.svc.SetCriterion(ctx, "@dev", story.ID, n, true, 0); err != nil {
			t.Fatal(err)
		}
		assertStatus(t, h, story.ID, core.StatusReview)
	}
}

func TestManualDoneLastTestPassingKeepsTaskWithSubtasksInReview(t *testing.T) {
	h := newHarness(t)
	h.manual()
	task := h.add("@dev", core.TypeTask, "t", "", withStatus(core.StatusTodo), withTests("x", "y"))
	h.add("@dev", core.TypeSubtask, "st", task.ID, withStatus(core.StatusDone))
	assertStatus(t, h, task.ID, core.StatusDoing)
	for _, n := range []string{"1", "2"} {
		if _, err := h.svc.SetTestState(ctx, "@dev", task.ID, n, core.TestPassing, 0); err != nil {
			t.Fatal(err)
		}
	}
	assertStatus(t, h, task.ID, core.StatusReview)
}

func TestManualDoneNewDoneChildKeepsParentOutOfDone(t *testing.T) {
	h := newHarness(t)
	h.manual()
	story := h.add("@dev", core.TypeStory, "s", "", withStatus(core.StatusTodo))
	h.add("@dev", core.TypeTask, "a", story.ID, withStatus(core.StatusDone))
	assertStatus(t, h, story.ID, core.StatusReview)
	h.add("@dev", core.TypeTask, "b", story.ID, withStatus(core.StatusDone))
	assertStatus(t, h, story.ID, core.StatusReview)
}

func TestManualDoneReparentAndDeleteKeepParentOutOfDone(t *testing.T) {
	h := newHarness(t)
	h.manual()
	story := h.add("@dev", core.TypeStory, "s", "", withStatus(core.StatusTodo))
	h.add("@dev", core.TypeTask, "done", story.ID, withStatus(core.StatusDone))
	moved := h.add("@dev", core.TypeTask, "moved", story.ID, withStatus(core.StatusTodo))
	removed := h.add("@dev", core.TypeTask, "removed", story.ID, withStatus(core.StatusTodo))
	assertStatus(t, h, story.ID, core.StatusDoing)

	other := h.add("@dev", core.TypeStory, "o", "", withStatus(core.StatusTodo))
	if _, err := h.svc.Edit(ctx, "@dev", moved.ID, core.Patch{Parent: &other.ID}, 0); err != nil {
		t.Fatal(err)
	}
	assertStatus(t, h, story.ID, core.StatusDoing)
	if _, err := h.svc.Remove(ctx, "@dev", removed.ID, false); err != nil {
		t.Fatal(err)
	}
	assertStatus(t, h, story.ID, core.StatusReview)
}

const importDonePlan = `
spec: SPEC.md
status: todo
items:
  - ref: e
    type: epic
    title: Epic
    children:
      - ref: s
        type: story
        title: Story
        children:
          - ref: a
            type: task
            title: A
            status: done
          - ref: b
            type: task
            title: B
            status: done
`

func TestManualDoneImportAndUpdateKeepParentsInReview(t *testing.T) {
	h := newHarness(t)
	h.manual()
	h.mustImport(importDonePlan, core.ImportOptions{})
	s, _ := h.svc.GetByRef(ctx, "s")
	e, _ := h.svc.GetByRef(ctx, "e")
	assertStatus(t, h, s.ID, core.StatusReview)
	assertStatus(t, h, e.ID, core.StatusReview)
	h.mustImport(importDonePlan+"          - ref: c\n            type: task\n            title: C\n            status: done\n", core.ImportOptions{Update: true})
	assertStatus(t, h, s.ID, core.StatusReview)
	assertStatus(t, h, e.ID, core.StatusReview)
}

func TestManualDoneParentMovedToDoneByHandStays(t *testing.T) {
	h := newHarness(t)
	h.manual()
	story := h.add("@dev", core.TypeStory, "s", "", withStatus(core.StatusTodo))
	task := h.add("@dev", core.TypeTask, "t", story.ID, withStatus(core.StatusDone))
	assertStatus(t, h, story.ID, core.StatusReview)
	h.mustMove("@dev", story.ID, core.StatusDone)
	assertStatus(t, h, story.ID, core.StatusDone)
	h.add("@dev", core.TypeTask, "extra", story.ID, withStatus(core.StatusDone))
	assertStatus(t, h, story.ID, core.StatusDone)
	if err := h.svc.Note(ctx, "@dev", task.ID, "n"); err != nil {
		t.Fatal(err)
	}
	assertStatus(t, h, story.ID, core.StatusDone)
}

func TestManualDoneSyncMovesParentToDoneAndItStays(t *testing.T) {
	h := newHarness(t)
	h.manual()
	story := h.add("@dev", core.TypeStory, "s", "", withStatus(core.StatusTodo))
	h.add("@dev", core.TypeTask, "t", story.ID, withStatus(core.StatusDone))
	assertStatus(t, h, story.ID, core.StatusReview)
	if _, err := h.svc.Sync(ctx, "@dev", "", false); err != nil {
		t.Fatal(err)
	}
	assertStatus(t, h, story.ID, core.StatusDone)
	h.add("@dev", core.TypeTask, "t2", story.ID, withStatus(core.StatusDone))
	assertStatus(t, h, story.ID, core.StatusDone)
}

func TestManualDoneImportDeclaringChildlessItemDoneKeepsIt(t *testing.T) {
	const plan = `
spec: SPEC.md
status: todo
items:
  - ref: s
    type: story
    title: Story
    status: done
`
	h := newHarness(t)
	h.manual()
	h.mustImport(plan, core.ImportOptions{})
	s, _ := h.svc.GetByRef(ctx, "s")
	assertStatus(t, h, s.ID, core.StatusDone)
	h.mustImport(plan, core.ImportOptions{Update: true})
	assertStatus(t, h, s.ID, core.StatusDone)
}
