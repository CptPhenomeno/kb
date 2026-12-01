package core

import "testing"

func TestCapReviewMovesStoryToDoingWhenTaskStarts(t *testing.T) {
	s := board(items(
		it("S", TypeStory, StatusTodo, ""),
		it("A", TypeTask, StatusDoing, "S"),
		it("B", TypeTask, StatusTodo, "S"),
	))
	assertMoves(t, PropagateWith(s, "S", StatusReview), move("S", StatusTodo, StatusDoing))
}

func TestCapReviewMovesStoryToReviewWhenAllTasksDone(t *testing.T) {
	s := board(items(
		it("S", TypeStory, StatusDoing, ""),
		it("A", TypeTask, StatusDone, "S"),
		it("B", TypeTask, StatusDone, "S"),
	))
	assertMoves(t, PropagateWith(s, "S", StatusReview), move("S", StatusDoing, StatusReview))
}

func TestCapReviewStopsBeforeDoingOrReviewWhenRequirementsBlock(t *testing.T) {
	// Blocked: doing is not enterable. The story stays in todo (nothing
	// earlier is valid with a started child either).
	s := board(items(
		it("X", TypeTask, StatusTodo, ""),
		it("S", TypeStory, StatusTodo, ""),
		it("A", TypeTask, StatusDoing, "S"),
	), blocks("X", "S"))
	assertMoves(t, PropagateWith(s, "S", StatusReview))

	// A failing own test blocks review: the story stops at doing.
	r := board(items(
		it("S", TypeStory, StatusDoing, ""),
		it("A", TypeTask, StatusDone, "S"),
	))
	r.Get("S").Tests = []Test{{Name: "x", State: TestFailing}}
	assertMoves(t, PropagateWith(r, "S", StatusReview))
}

func TestCapReviewNeverMovesParentToDone(t *testing.T) {
	s := board(items(
		it("S", TypeStory, StatusReview, ""),
		it("A", TypeTask, StatusDone, "S"),
	))
	assertMoves(t, PropagateWith(s, "S", StatusReview))
	assertMoves(t, PropagateWith(s, "S", StatusDone), move("S", StatusReview, StatusDone))
}

func TestBlockedParentThatNoLongerMeetsItsStatusRegressesWithCapReview(t *testing.T) {
	s := board(items(
		it("S", TypeStory, StatusReview, ""),
		it("A", TypeTask, StatusDone, "S"),
	))
	s.Get("S").Tests = []Test{{Name: "x", State: TestFailing}}
	assertMoves(t, PropagateWith(s, "S", StatusReview), move("S", StatusReview, StatusDoing))
}

func TestBlockedParentThatNoLongerMeetsItsStatusRegressesWithCapDone(t *testing.T) {
	s := board(items(
		it("S", TypeStory, StatusReview, ""),
		it("A", TypeTask, StatusDone, "S"),
	))
	s.Get("S").Tests = []Test{{Name: "x", State: TestFailing}}
	assertMoves(t, PropagateWith(s, "S", StatusDone), move("S", StatusReview, StatusDoing))
	assertMoves(t, Propagate(s, "S"), move("S", StatusReview, StatusDoing))
}

func TestCapReviewStillRegressesParentOutOfDone(t *testing.T) {
	s := board(items(
		it("S", TypeStory, StatusDone, ""),
		it("A", TypeTask, StatusDone, "S"),
		it("NEW", TypeTask, StatusBacklog, "S"),
	))
	assertMoves(t, PropagateWith(s, "S", StatusReview), move("S", StatusDone, StatusDoing))
}

func TestCapReviewRegressesAcrossSeveralLevels(t *testing.T) {
	s := board(items(
		it("E", TypeEpic, StatusDone, ""),
		it("S", TypeStory, StatusDone, "E"),
		it("T", TypeTask, StatusDoing, "S"),
	))
	assertMoves(t, PropagateWith(s, "S", StatusReview),
		move("S", StatusDone, StatusDoing), move("E", StatusDone, StatusDoing))
}

func TestCapDoneKeepsTheExistingPropagation(t *testing.T) {
	s := board(items(
		it("S", TypeStory, StatusReview, ""),
		it("A", TypeTask, StatusDone, "S"),
	))
	assertMoves(t, PropagateWith(s, "S", StatusDone), move("S", StatusReview, StatusDone))
	t2 := board(items(
		it("S", TypeStory, StatusTodo, ""),
		it("A", TypeTask, StatusDoing, "S"),
	))
	assertMoves(t, PropagateWith(t2, "S", StatusDone), move("S", StatusTodo, StatusDoing))
}
