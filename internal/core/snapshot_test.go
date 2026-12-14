package core

import (
	"strings"
	"testing"
)

func TestSubtreesIsTheUnionOfTheSubtreesEachCardOnceInBoardOrder(t *testing.T) {
	s := NewSnapshot([]*Item{
		{ID: "KB-1", Type: TypeEpic},
		{ID: "KB-2", Type: TypeStory, Parent: "KB-1"},
		{ID: "KB-3", Type: TypeTask, Parent: "KB-2"},
		{ID: "KB-4", Type: TypeEpic},
		{ID: "KB-5", Type: TypeEpic},
	}, nil)
	ids := func(items []*Item) string {
		var out []string
		for _, it := range items {
			out = append(out, it.ID)
		}
		return strings.Join(out, ",")
	}
	if got := ids(s.Subtrees("KB-5", "KB-1")); got != "KB-1,KB-2,KB-3,KB-5" {
		t.Fatalf("got %s", got)
	}
	if got := ids(s.Subtrees("KB-2", "KB-1", "KB-3")); got != "KB-1,KB-2,KB-3" {
		t.Fatalf("overlap duplicated: %s", got)
	}
	if got := ids(s.Subtrees()); got != "" {
		t.Fatalf("no roots = %q", got)
	}
}

func statusBoard() *Snapshot {
	return NewSnapshot([]*Item{
		{ID: "KB-1", Type: TypeEpic, Status: StatusDone},
		{ID: "KB-2", Type: TypeStory, Parent: "KB-1", Status: StatusDone},
		{ID: "KB-3", Type: TypeTask, Parent: "KB-2", Status: StatusTodo},
		{ID: "KB-4", Type: TypeTask, Parent: "KB-2", Status: StatusDone},
		{ID: "KB-5", Type: TypeEpic, Status: StatusDone},
	}, nil)
}

func joinIDs(items []*Item) string {
	var out []string
	for _, it := range items {
		out = append(out, it.ID)
	}
	return strings.Join(out, ",")
}

func TestParseStatusListSplitsOnCommaAndPipeAndAccumulates(t *testing.T) {
	got, err := ParseStatusList([]string{"todo,doing", "review|todo"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0] != StatusTodo || got[1] != StatusDoing || got[2] != StatusReview {
		t.Fatalf("got %v", got)
	}
}

func TestParseStatusListRejectsUnknownStatusListingTheAllowedOnes(t *testing.T) {
	_, err := ParseStatusList([]string{"todo,chiuso"})
	if err == nil || !strings.Contains(err.Error(), `"chiuso"`) ||
		!strings.Contains(err.Error(), "backlog, todo, doing, review, done") {
		t.Fatalf("err = %v", err)
	}
}

func TestFilterByStatusKeepsAncestorsWithTheirStatus(t *testing.T) {
	s := statusBoard()
	got := s.FilterByStatus(s.Items(), []Status{StatusTodo})
	if joinIDs(got) != "KB-1,KB-2,KB-3" {
		t.Fatalf("got %s", joinIDs(got))
	}
}

func TestFilterByStatusNeverClimbsAboveTheGivenCards(t *testing.T) {
	s := statusBoard()
	got := s.FilterByStatus(s.Subtrees("KB-2"), []Status{StatusTodo})
	if joinIDs(got) != "KB-2,KB-3" {
		t.Fatalf("got %s", joinIDs(got))
	}
}

func TestParseStatusListRejectsAnEmptyList(t *testing.T) {
	for _, v := range []string{"", ",", " | ,"} {
		if _, err := ParseStatusList([]string{v}); err == nil || !strings.Contains(err.Error(), "at least one status") {
			t.Fatalf("%q: err = %v", v, err)
		}
	}
}
