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
