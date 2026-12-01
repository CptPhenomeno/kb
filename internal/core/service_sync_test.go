package core_test

import (
	"context"
	"errors"
	"testing"

	"github.com/CptPhenomeno/kb/internal/core"
)

func (h *harness) sync(actor string, dry bool) []core.DerivedMove {
	h.t.Helper()
	moves, err := h.svc.Sync(ctx, actor, "", dry)
	if err != nil {
		h.t.Fatalf("Sync: %v", err)
	}
	if moves == nil {
		h.t.Fatal("Sync returned nil moves")
	}
	return moves
}

// misaligned builds a story with two done tasks, left in todo because
// propagation was off when they were completed.
func (h *harness) misaligned() (story, a, b *core.Item) {
	h.manual()
	story = h.add("@dev", core.TypeStory, "s", "", withStatus(core.StatusTodo))
	a = h.add("@dev", core.TypeTask, "a", story.ID, withStatus(core.StatusDone))
	b = h.add("@dev", core.TypeTask, "b", story.ID, withStatus(core.StatusDone))
	h.forceStatus(story.ID, core.StatusTodo)
	return
}

func TestSyncAdvancesStoryWhoseTasksAreAllDone(t *testing.T) {
	h := newHarness(t)
	story, _, _ := h.misaligned()
	h.svc.ManualDone = false
	moves := h.sync("@dev", false)
	if len(moves) != 1 || moves[0] != (core.DerivedMove{ID: story.ID, From: core.StatusTodo, To: core.StatusDone}) {
		t.Fatalf("moves = %v", moves)
	}
	assertStatus(t, h, story.ID, core.StatusDone)
}

func TestSyncRegressesParentThatNoLongerMeetsItsStatus(t *testing.T) {
	h := newHarness(t)
	story := h.add("@dev", core.TypeStory, "s", "", withStatus(core.StatusTodo))
	h.add("@dev", core.TypeTask, "t", story.ID, withStatus(core.StatusTodo))
	// Force the story to done under a todo child through a manual write.
	h.forceStatus(story.ID, core.StatusDone)
	moves := h.sync("@dev", false)
	if len(moves) != 1 || moves[0].ID != story.ID || moves[0].From != core.StatusDone || moves[0].To != core.StatusDoing {
		t.Fatalf("moves = %v", moves)
	}
	assertStatus(t, h, story.ID, core.StatusDoing)
}

func TestSyncEvaluatesChildrenBeforeParents(t *testing.T) {
	h := newHarness(t)
	h.manual()
	epic := h.add("@dev", core.TypeEpic, "e", "", withStatus(core.StatusTodo))
	story := h.add("@dev", core.TypeStory, "s", epic.ID, withStatus(core.StatusTodo))
	task := h.add("@dev", core.TypeTask, "t", story.ID, withStatus(core.StatusTodo))
	h.add("@dev", core.TypeSubtask, "st", task.ID, withStatus(core.StatusDoing))
	h.resetParents()
	moves := h.sync("@dev", false)
	var got []string
	for _, m := range moves {
		got = append(got, m.ID)
	}
	want := []string{task.ID, story.ID, epic.ID}
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("order = %v, want %v", got, want)
	}
	for _, m := range moves {
		if m.To != core.StatusDoing {
			t.Fatalf("move %v, want every parent to doing", m)
		}
	}
}

func TestSyncOrdersItemsOfTheSameDepthByID(t *testing.T) {
	h := newHarness(t)
	h.manual()
	var stories []*core.Item
	for i := 0; i < 10; i++ {
		s := h.add("@dev", core.TypeStory, "s", "", withStatus(core.StatusTodo))
		h.add("@dev", core.TypeTask, "t", s.ID, withStatus(core.StatusDoing))
		stories = append(stories, s)
	}
	h.resetParents()
	moves := h.sync("@dev", false)
	if len(moves) != len(stories) {
		t.Fatalf("moves = %v", moves)
	}
	for i, m := range moves {
		if m.ID != stories[i].ID {
			t.Fatalf("move %d is %s, want %s (natural id order)", i, m.ID, stories[i].ID)
		}
	}
}

func TestSyncMovesEachItemAtMostOnce(t *testing.T) {
	h := newHarness(t)
	h.manual()
	epic := h.add("@dev", core.TypeEpic, "e", "", withStatus(core.StatusTodo))
	story := h.add("@dev", core.TypeStory, "s", epic.ID, withStatus(core.StatusTodo))
	h.add("@dev", core.TypeTask, "a", story.ID, withStatus(core.StatusDoing))
	h.add("@dev", core.TypeTask, "b", story.ID, withStatus(core.StatusDoing))
	h.resetParents()
	seen := map[string]bool{}
	for _, m := range h.sync("@dev", false) {
		if seen[m.ID] {
			t.Fatalf("%s moved twice", m.ID)
		}
		seen[m.ID] = true
	}
	if len(seen) != 2 {
		t.Fatalf("moved %v, want story and epic", seen)
	}
}

func TestSyncStopsParentWhereRequirementsBlock(t *testing.T) {
	h := newHarness(t)
	h.manual()
	story := h.add("@dev", core.TypeStory, "s", "", withStatus(core.StatusTodo), withCriteria("unchecked"))
	h.add("@dev", core.TypeTask, "t", story.ID, withStatus(core.StatusDone))
	h.resetParents()
	moves := h.sync("@dev", false)
	if len(moves) != 1 || moves[0].To != core.StatusReview {
		t.Fatalf("moves = %v, want story to stop at review", moves)
	}
	assertStatus(t, h, story.ID, core.StatusReview)
}

func TestSyncAdvancesParentsEvenWhenAdvanceIsOff(t *testing.T) {
	h := newHarness(t)
	story, _, _ := h.misaligned()
	if !h.svc.ManualDone {
		t.Fatal("service should have advance off")
	}
	h.sync("@dev", false)
	assertStatus(t, h, story.ID, core.StatusDone)
	if !h.svc.ManualDone {
		t.Fatal("Sync must not change the service setting")
	}
}

func TestSyncWritesDerivedMovedEventsByTheActor(t *testing.T) {
	h := newHarness(t)
	story, _, _ := h.misaligned()
	h.sync("@sync-actor", false)
	ev := lastEvent(t, h, story.ID)
	if ev.Kind != core.EventMoved || ev.Actor != "@sync-actor" ||
		ev.Data["derived"] != true || ev.Data["from"] != "todo" || ev.Data["to"] != "done" {
		t.Fatalf("event = %+v", ev)
	}
	if got := h.get(story.ID).UpdatedBy; got != "@sync-actor" {
		t.Fatalf("updated by %q", got)
	}
}

func TestSyncPutsMovedItemsAtTheBottomOfTheColumn(t *testing.T) {
	h := newHarness(t)
	story, _, _ := h.misaligned()
	other := h.add("@dev", core.TypeTask, "other", "", withStatus(core.StatusDone))
	h.sync("@dev", false)
	col := core.Column(mustBoard(t, h), core.StatusDone)
	if last := col[len(col)-1]; last.ID != story.ID {
		t.Fatalf("last of done is %s, want %s (other is %s)", last.ID, story.ID, other.ID)
	}
}

func TestSyncRollsBackEveryMoveWhenOneWriteFails(t *testing.T) {
	h := newHarness(t)
	h.manual()
	var ids []string
	for i := 0; i < 2; i++ {
		s := h.add("@dev", core.TypeStory, "s", "", withStatus(core.StatusTodo))
		h.add("@dev", core.TypeTask, "t", s.ID, withStatus(core.StatusDoing))
		ids = append(ids, s.ID)
	}
	h.resetParents()
	moved := func(id string) (n int) {
		for _, ev := range h.history(id) {
			if ev.Kind == core.EventMoved {
				n++
			}
		}
		return n
	}
	before := []int{moved(ids[0]), moved(ids[1])}
	boom := errors.New("boom")
	svc := *h.svc
	svc.Store = &failingStore{Store: h.svc.Store, failOn: 2, err: boom}
	if _, err := svc.Sync(ctx, "@dev", "", false); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	for i, id := range ids {
		assertStatus(t, h, id, core.StatusTodo)
		if moved(id) != before[i] {
			t.Fatalf("%s kept a moved event", id)
		}
	}
}

func TestSyncDryRunReturnsTheMovesAndWritesNothing(t *testing.T) {
	h := newHarness(t)
	story, _, _ := h.misaligned()
	before, _ := h.svc.Log(ctx, core.LogFilter{})
	version := h.get(story.ID).Version
	moves := h.sync("@dev", true)
	if len(moves) != 1 || moves[0].ID != story.ID || moves[0].To != core.StatusDone {
		t.Fatalf("moves = %v", moves)
	}
	assertStatus(t, h, story.ID, core.StatusTodo)
	if got := h.get(story.ID).Version; got != version {
		t.Fatalf("version %d, want %d", got, version)
	}
	if after, _ := h.svc.Log(ctx, core.LogFilter{}); len(after) != len(before) {
		t.Fatalf("dry run wrote %d events", len(after)-len(before))
	}
}

func TestSyncOnAnAlignedBoardReturnsAnEmptyList(t *testing.T) {
	h := newHarness(t)
	story := h.add("@dev", core.TypeStory, "s", "", withStatus(core.StatusTodo))
	h.add("@dev", core.TypeTask, "t", story.ID, withStatus(core.StatusTodo))
	if moves := h.sync("@dev", false); len(moves) != 0 {
		t.Fatalf("moves = %v", moves)
	}
	if moves := newHarness(t).sync("@dev", false); len(moves) != 0 {
		t.Fatalf("empty board moves = %v", moves)
	}
}

func mustBoard(t *testing.T, h *harness) *core.Snapshot {
	t.Helper()
	s, err := h.svc.Board(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// resetParents puts every item with children back in todo, the way a board
// looks when its parents were left behind (for instance before the cap).
func (h *harness) resetParents() {
	h.t.Helper()
	snap, err := h.svc.Board(ctx)
	if err != nil {
		h.t.Fatal(err)
	}
	for _, it := range snap.Items() {
		if len(snap.Children(it.ID)) > 0 {
			h.forceStatus(it.ID, core.StatusTodo)
		}
	}
}

// forceStatus rewrites an item's status behind the rules' back.
func (h *harness) forceStatus(id string, to core.Status) {
	h.t.Helper()
	err := h.db.Transact(ctx, func(tx core.Tx) error {
		it, err := tx.GetItem(id)
		if err != nil {
			return err
		}
		it.Status = to
		return tx.UpdateItem(it, it.Version)
	})
	if err != nil {
		h.t.Fatal(err)
	}
}

// failingStore fails the failOn-th AppendEvent of a transaction.
type failingStore struct {
	core.Store
	failOn int
	err    error
}

func (f *failingStore) Transact(c context.Context, fn func(core.Tx) error) error {
	return f.Store.Transact(c, func(tx core.Tx) error {
		return fn(&failingTx{Tx: tx, left: f.failOn, err: f.err})
	})
}

type failingTx struct {
	core.Tx
	left int
	err  error
}

func (t *failingTx) AppendEvent(e *core.Event) error {
	if t.left--; t.left == 0 {
		return t.err
	}
	return t.Tx.AppendEvent(e)
}

func TestSyncTakesParentsToDoneEvenWithManualDone(t *testing.T) {
	h := newHarness(t)
	story, _, _ := h.misaligned()
	if !h.svc.ManualDone {
		t.Fatal("service must have manual done")
	}
	moves := h.sync("@dev", false)
	if len(moves) != 1 || moves[0].To != core.StatusDone {
		t.Fatalf("moves = %v", moves)
	}
	assertStatus(t, h, story.ID, core.StatusDone)
}
