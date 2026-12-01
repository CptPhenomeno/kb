package core_test

import (
	"errors"
	"testing"

	"github.com/CptPhenomeno/kb/internal/core"
)

func (h *harness) syncID(id string) []core.DerivedMove {
	h.t.Helper()
	moves, err := h.svc.Sync(ctx, "@dev", id, false)
	if err != nil {
		h.t.Fatalf("Sync(%s): %v", id, err)
	}
	return moves
}

// scopedBoard builds epic > story > task > subtask plus a sibling story
// branch, all misaligned: every parent sits in todo under a doing child.
func (h *harness) scopedBoard() (epic, story, task, sibling *core.Item) {
	h.manual()
	epic = h.add("@dev", core.TypeEpic, "e", "", withStatus(core.StatusTodo))
	story = h.add("@dev", core.TypeStory, "s", epic.ID, withStatus(core.StatusTodo))
	task = h.add("@dev", core.TypeTask, "t", story.ID, withStatus(core.StatusTodo))
	h.add("@dev", core.TypeSubtask, "st", task.ID, withStatus(core.StatusDoing))
	sibling = h.add("@dev", core.TypeStory, "other", epic.ID, withStatus(core.StatusTodo))
	h.add("@dev", core.TypeTask, "ot", sibling.ID, withStatus(core.StatusDoing))
	h.resetParents()
	return
}

func ids(moves []core.DerivedMove) []string {
	out := []string{}
	for _, m := range moves {
		out = append(out, m.ID)
	}
	return out
}

func TestSyncWithIDRealignsItsSubtree(t *testing.T) {
	h := newHarness(t)
	_, story, task, _ := h.scopedBoard()
	h.syncID(story.ID)
	assertStatus(t, h, task.ID, core.StatusDoing)
	assertStatus(t, h, story.ID, core.StatusDoing)
}

func TestSyncWithIDThenRealignsItsAncestors(t *testing.T) {
	h := newHarness(t)
	epic, story, task, _ := h.scopedBoard()
	got := ids(h.syncID(story.ID))
	want := []string{task.ID, story.ID, epic.ID}
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("order = %v, want %v", got, want)
	}
	assertStatus(t, h, epic.ID, core.StatusDoing)
}

func TestSyncWithIDLeavesSiblingBranchesUntouched(t *testing.T) {
	h := newHarness(t)
	_, story, _, sibling := h.scopedBoard()
	for _, id := range ids(h.syncID(story.ID)) {
		if id == sibling.ID {
			t.Fatal("sibling branch moved")
		}
	}
	assertStatus(t, h, sibling.ID, core.StatusTodo)
}

func TestSyncWithUnknownIDIsNotFound(t *testing.T) {
	h := newHarness(t)
	h.scopedBoard()
	for _, dry := range []bool{false, true} {
		if _, err := h.svc.Sync(ctx, "@dev", "KB-999", dry); !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("dry=%v err = %v, want ErrNotFound", dry, err)
		}
	}
}

func TestSyncWithALeafIDAndAlignedAncestorsReturnsNoMoves(t *testing.T) {
	h := newHarness(t)
	epic := h.add("@dev", core.TypeEpic, "e", "", withStatus(core.StatusDoing))
	story := h.add("@dev", core.TypeStory, "s", epic.ID, withStatus(core.StatusDoing))
	task := h.add("@dev", core.TypeTask, "t", story.ID, withStatus(core.StatusDoing))
	moves := h.syncID(task.ID)
	if moves == nil || len(moves) != 0 {
		t.Fatalf("moves = %#v, want empty non-nil", moves)
	}
}
