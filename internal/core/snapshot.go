package core

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Snapshot is an in-memory view of the part of the board a rule needs:
// items (with their parent links) and relations. Rules are pure functions
// over a Snapshot, so they can be tested without a database.
type Snapshot struct {
	items     map[string]*Item
	Relations []Relation
}

// NewSnapshot builds a snapshot from items and relations. Items are shared,
// not copied.
func NewSnapshot(items []*Item, rels []Relation) *Snapshot {
	s := &Snapshot{items: make(map[string]*Item, len(items)), Relations: rels}
	for _, it := range items {
		s.items[it.ID] = it
	}
	return s
}

// Get returns the item with the given ID, or nil.
func (s *Snapshot) Get(id string) *Item { return s.items[id] }

// Items returns every item, ordered by ID.
func (s *Snapshot) Items() []*Item {
	out := make([]*Item, 0, len(s.items))
	for _, it := range s.items {
		out = append(out, it)
	}
	slices.SortFunc(out, func(a, b *Item) int { return CompareIDs(a.ID, b.ID) })
	return out
}

// Children returns the direct children of an item, ordered by position and ID.
func (s *Snapshot) Children(id string) []*Item {
	var out []*Item
	for _, it := range s.items {
		if it.Parent == id && id != "" {
			out = append(out, it)
		}
	}
	slices.SortFunc(out, byPosition)
	return out
}

// Ancestors returns the parent chain of an item, nearest first.
func (s *Snapshot) Ancestors(id string) []*Item {
	var out []*Item
	seen := map[string]bool{id: true}
	cur := s.items[id]
	for cur != nil && cur.Parent != "" && !seen[cur.Parent] {
		seen[cur.Parent] = true
		cur = s.items[cur.Parent]
		if cur != nil {
			out = append(out, cur)
		}
	}
	return out
}

// Descendants returns every item below id, depth first, children ordered
// by position.
func (s *Snapshot) Descendants(id string) []*Item {
	var out []*Item
	var walk func(string)
	walk = func(parent string) {
		for _, c := range s.Children(parent) {
			out = append(out, c)
			walk(c.ID)
		}
	}
	walk(id)
	return out
}

// isDescendant reports whether candidate lies below id.
func (s *Snapshot) isDescendant(id, candidate string) bool {
	for _, a := range s.Ancestors(candidate) {
		if a.ID == id {
			return true
		}
	}
	return false
}

func byPosition(a, b *Item) int {
	if c := cmp.Compare(a.Position, b.Position); c != 0 {
		return c
	}
	return CompareIDs(a.ID, b.ID)
}

// CompareIDs orders item IDs naturally, so that KB-9 comes before KB-10.
func CompareIDs(a, b string) int {
	ap, an := splitID(a)
	bp, bn := splitID(b)
	if c := cmp.Compare(ap, bp); c != 0 {
		return c
	}
	if an >= 0 && bn >= 0 {
		if c := cmp.Compare(an, bn); c != 0 {
			return c
		}
	}
	return cmp.Compare(a, b)
}

// splitID splits "KB-17" into ("KB", 17). IDs without a numeric suffix
// return -1 as number.
func splitID(id string) (string, int) {
	i := strings.LastIndexByte(id, '-')
	if i < 0 {
		return id, -1
	}
	n, err := strconv.Atoi(id[i+1:])
	if err != nil {
		return id, -1
	}
	return id[:i], n
}

// Subtrees returns the union of the subtrees rooted at the given IDs: each
// root and all its descendants, every card once, in board order (the order
// of Items). An ID already inside another root's subtree adds nothing. IDs
// that are not on the board are ignored; callers validate them first.
func (s *Snapshot) Subtrees(ids ...string) []*Item {
	keep := make(map[string]bool)
	for _, id := range ids {
		if s.items[id] == nil {
			continue
		}
		keep[id] = true
		for _, d := range s.Descendants(id) {
			keep[d.ID] = true
		}
	}
	var out []*Item
	for _, it := range s.Items() {
		if keep[it.ID] {
			out = append(out, it)
		}
	}
	return out
}

// ParseStatusList parses repeatable status flag values, each one a list of
// status names separated by commas or pipes. The result accumulates every
// value, without duplicates, in the order first given. An unknown name is an
// ErrInvalidValue error that lists the allowed statuses; so is a list that
// names no status at all (empty, or only separators and spaces).
func ParseStatusList(values []string) ([]Status, error) {
	var out []Status
	seen := map[Status]bool{}
	for _, v := range values {
		for _, name := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == '|' }) {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			st, err := ParseStatus(name)
			if err != nil {
				return nil, fmt.Errorf("%w: unknown status %q; allowed: %s", ErrInvalidValue, name, allowedStatuses())
			}
			if !seen[st] {
				seen[st] = true
				out = append(out, st)
			}
		}
	}
	if len(values) > 0 && len(out) == 0 {
		return nil, fmt.Errorf("%w: give at least one status; allowed: %s", ErrInvalidValue, allowedStatuses())
	}
	return out, nil
}

func allowedStatuses() string {
	var names []string
	for _, s := range Statuses() {
		names = append(names, s.String())
	}
	return strings.Join(names, ", ")
}

// FilterByStatus keeps, among cards, those whose status is in statuses plus
// their ancestors, and never a card outside cards: ancestors are only taken
// from the given set, so they stop at the roots of a subtree selection (with
// the whole board they climb to the root). The result keeps board order.
func (s *Snapshot) FilterByStatus(cards []*Item, statuses []Status) []*Item {
	want := make(map[Status]bool, len(statuses))
	for _, st := range statuses {
		want[st] = true
	}
	return s.FilterWithAncestors(cards, func(it *Item) bool { return want[it.Status] })
}

// FilterWithAncestors keeps, among cards, those that satisfy keep plus their
// ancestors, never a card outside cards. It is the selection shared by the
// CLI export and the TUI export, so both stay consistent. Board order.
func (s *Snapshot) FilterWithAncestors(cards []*Item, keepCard func(*Item) bool) []*Item {
	in := make(map[string]bool, len(cards))
	for _, it := range cards {
		in[it.ID] = true
	}
	keep := make(map[string]bool)
	for _, it := range cards {
		if !keepCard(it) {
			continue
		}
		for cur := it; cur != nil && in[cur.ID] && !keep[cur.ID]; cur = s.items[cur.Parent] {
			keep[cur.ID] = true
		}
	}
	var out []*Item
	for _, it := range cards {
		if keep[it.ID] {
			out = append(out, it)
		}
	}
	return out
}
