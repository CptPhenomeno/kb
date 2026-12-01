package core

import "slices"

// DerivedMove is a status change computed by propagation rather than
// requested by an actor. It is recorded as a moved event with derived: true.
type DerivedMove struct {
	ID   string
	From Status
	To   Status
}

// IndicatedStatus is the status the children of an item point to
// (SPEC.md §4.6). The caller guarantees children is not empty.
func IndicatedStatus(children []*Item) Status {
	allDone, allReviewOrDone, anyStarted, anyTodo := true, true, false, false
	for _, c := range children {
		allDone = allDone && c.Status == StatusDone
		allReviewOrDone = allReviewOrDone && !c.Status.Before(StatusReview)
		anyStarted = anyStarted || !c.Status.Before(StatusDoing)
		anyTodo = anyTodo || c.Status == StatusTodo
	}
	switch {
	case allDone:
		return StatusDone
	case allReviewOrDone:
		return StatusReview
	case anyStarted:
		return StatusDoing
	case anyTodo:
		return StatusTodo
	default:
		return StatusBacklog
	}
}

// Propagate re-evaluates start and then its ancestors, and returns the
// derived moves to apply, nearest first. It stops at the first item whose
// status does not change. The snapshot is not modified.
//
// For every item with children:
//   - advance: if the children indicate a later status, the item moves to
//     the most advanced status up to the indicated one whose entry
//     requirements hold;
//   - regress: otherwise, if the item no longer meets the requirements of
//     its current status, it moves to the most advanced earlier status whose
//     entry requirements hold, or stays if there is none.
//
// Requirements are checked on entry only, so being blocked never makes an
// item leave doing (SPEC.md §4.7).
func Propagate(s *Snapshot, start string) []DerivedMove {
	return PropagateWith(s, start, StatusDone)
}

// PropagateWith is Propagate with the advance capped: a parent is never
// moved forward past max (review when auto_move_to_done is off, SPEC.md
// MTD-2; done otherwise). Regression is not capped and climbs the hierarchy.
func PropagateWith(s *Snapshot, start string, max Status) []DerivedMove {
	sim := s.clone()
	var moves []DerivedMove
	for id := start; id != ""; {
		item := sim.Get(id)
		if item == nil {
			break
		}
		to, ok := nextStatus(sim, item, max)
		if !ok {
			break
		}
		moves = append(moves, DerivedMove{ID: id, From: item.Status, To: to})
		item.Status = to
		id = item.Parent
	}
	return moves
}

// nextStatus returns the status item should move to, if any. The status
// indicated by the children is capped at max, then the item moves to the most
// advanced status up to it whose entry requirements hold. When there is none
// it falls through to the regress branch.
func nextStatus(s *Snapshot, item *Item, max Status) (Status, bool) {
	children := s.Children(item.ID)
	if len(children) == 0 {
		return item.Status, false
	}
	indicated := IndicatedStatus(children)
	if max.Before(indicated) {
		indicated = max
	}
	for st := indicated; item.Status.Before(st); st-- {
		if len(CheckRequirements(s, item, st)) == 0 {
			return st, true
		}
	}
	if stillValid(s, item) {
		return item.Status, false
	}
	for st := item.Status - 1; st >= StatusBacklog; st-- {
		if len(CheckRequirements(s, item, st)) == 0 {
			return st, true
		}
	}
	return item.Status, false
}

// stillValid reports whether item still meets the requirements of its
// current status. Being blocked is ignored: it only matters on entry.
func stillValid(s *Snapshot, item *Item) bool {
	if item.Status == StatusDoing {
		return true
	}
	return len(CheckRequirements(s, item, item.Status)) == 0
}

// clone returns a copy of the snapshot whose items can be mutated without
// affecting the original. Slices inside items are shared and must not be
// modified through the clone.
func (s *Snapshot) clone() *Snapshot {
	items := make([]*Item, 0, len(s.items))
	for _, it := range s.items {
		cp := *it
		items = append(items, &cp)
	}
	return NewSnapshot(items, slices.Clone(s.Relations))
}

// SyncMoves realigns every item with children of the board with its
// children, applying both advance and regress whatever the board's
// auto_move_to_done says, and returns the derived moves to apply in order.
// The snapshot is not modified.
func SyncMoves(s *Snapshot) []DerivedMove {
	return syncItems(s, s.Items())
}

// SyncScopeMoves is SyncMoves limited to id: the items with children in the
// subtree of id (id included), then its ancestors. Deepest-first ordering
// evaluates the ancestors after the subtree. An empty id means the whole
// board; an unknown id is ErrNotFound. The snapshot is not modified.
func SyncScopeMoves(s *Snapshot, id string) ([]DerivedMove, error) {
	if id == "" {
		return SyncMoves(s), nil
	}
	root := s.Get(id)
	if root == nil {
		return nil, wrapf(ErrNotFound, "item %s", id)
	}
	candidates := append([]*Item{root}, s.Descendants(id)...)
	candidates = append(candidates, s.Ancestors(id)...)
	return syncItems(s, candidates), nil
}

// syncItems evaluates the items of candidates that have children, deepest
// first and by id within a level, so a parent is judged after its children
// were realigned. Each item moves at most once.
func syncItems(s *Snapshot, candidates []*Item) []DerivedMove {
	sim := s.clone()
	type entry struct {
		id    string
		depth int
	}
	var order []entry
	for _, c := range candidates {
		if len(sim.Children(c.ID)) > 0 {
			order = append(order, entry{c.ID, len(sim.Ancestors(c.ID))})
		}
	}
	slices.SortFunc(order, func(a, b entry) int {
		if a.depth != b.depth {
			return b.depth - a.depth
		}
		return CompareIDs(a.id, b.id)
	})
	moves := []DerivedMove{}
	for _, e := range order {
		item := sim.Get(e.id)
		to, ok := nextStatus(sim, item, StatusDone)
		if !ok {
			continue
		}
		moves = append(moves, DerivedMove{ID: e.id, From: item.Status, To: to})
		item.Status = to
	}
	return moves
}
