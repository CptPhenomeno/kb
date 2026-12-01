package tui

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/CptPhenomeno/kb/internal/core"
	"github.com/CptPhenomeno/kb/internal/store"
)

func TestMovingAChildAdvancesTheParentToDoingWhenAutoMoveToDoneIsOff(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "kb.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	svc := &core.Service{Store: db, Now: func() time.Time { return testNow }, Prefix: "KB",
		ClaimTTL: 15 * time.Minute, ManualDone: true}
	ctx := context.Background()
	if _, err := svc.Create(ctx, "@dev", core.Item{Type: core.TypeStory, Title: "Story", Status: core.StatusTodo}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, "@dev", core.Item{Type: core.TypeTask, Title: "Child", Status: core.StatusTodo, Parent: "KB-1"}); err != nil {
		t.Fatal(err)
	}
	m := New(ctx, NewBackend(svc, db), Options{Project: "demo", Actor: "@dev", Now: func() time.Time { return testNow }, Loc: time.UTC})
	m.tickEvery = 0
	send(t, m, windowSize(160, 48))
	runCmd(t, m, m.Init(), 0)
	// The story sorts first in To do; the child is the next card down.
	press(t, m, "down")
	if m.selectedID() != "KB-2" {
		t.Fatalf("selected %s, want the child KB-2", m.selectedID())
	}
	press(t, m, "shift+right")
	if got := status(t, svc, "KB-2"); got != core.StatusDoing {
		t.Fatalf("child is %s, want doing", got)
	}
	if got := status(t, svc, "KB-1"); got != core.StatusDoing {
		t.Fatalf("parent is %s, want it to follow to doing", got)
	}
}

func TestMovingTheLastChildToDoneLeavesTheParentInReviewWhenAutoMoveToDoneIsOff(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "kb.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	svc := &core.Service{Store: db, Now: func() time.Time { return testNow }, Prefix: "KB",
		ClaimTTL: 15 * time.Minute, ManualDone: true}
	ctx := context.Background()
	if _, err := svc.Create(ctx, "@dev", core.Item{Type: core.TypeStory, Title: "Story", Status: core.StatusReview}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, "@dev", core.Item{Type: core.TypeTask, Title: "Child", Status: core.StatusReview, Parent: "KB-1"}); err != nil {
		t.Fatal(err)
	}
	m := New(ctx, NewBackend(svc, db), Options{Project: "demo", Actor: "@dev", Now: func() time.Time { return testNow }, Loc: time.UTC})
	m.tickEvery = 0
	send(t, m, windowSize(160, 48))
	runCmd(t, m, m.Init(), 0)
	// The story sorts first in Review; the child is the next card down.
	press(t, m, "right", "right", "right")
	press(t, m, "down")
	if m.selectedID() != "KB-2" {
		t.Fatalf("selected %s, want the child KB-2", m.selectedID())
	}
	press(t, m, "shift+right")
	if got := status(t, svc, "KB-2"); got != core.StatusDone {
		t.Fatalf("child is %s, want done", got)
	}
	if got := status(t, svc, "KB-1"); got != core.StatusReview {
		t.Fatalf("parent is %s, want it to stay in review", got)
	}
}
