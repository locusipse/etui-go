package etui

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The items of a view: how they are loaded and which rows they make.

// node is a loaded item, made ready to draw off the drawing loop. The root of
// a view is a node with no item.
type node struct {
	item          Item
	title, status string // clean, one line
	find          string // what a filter searches
	parent        *node
	kids          []*node
	loaded        bool               // kids are the item's children
	cancel        context.CancelFunc // of the load of kids; nil when none runs
	err           string             // why the load of kids failed
}

// within reports whether an ancestor of n has its ID. Such an item is not
// opened, or a source whose tree loops would be loaded for ever.
func (n *node) within() bool {
	for p := n.parent; p != nil; p = p.parent {
		if p.item.ID == n.item.ID {
			return true
		}
	}
	return false
}

// What a row shows.
type rowKind int

const (
	itemRow    rowKind = iota
	loadingRow         // the children of an open branch are on their way
	errorRow           // and could not be loaded
)

// row is a line of the list. A row that is not an item cannot be selected.
type row struct {
	kind  rowKind
	n     *node // the item, or the branch a note is about
	depth int
}

// rows lists what is shown of a view. With a filter, that is every loaded item
// that matches and the items above it, open or not.
func rows(root *node, open map[string]bool, filter string) []row {
	var out []row
	var walk func(*node, int)
	walk = func(n *node, depth int) {
		for _, k := range n.kids {
			at := len(out)
			out = append(out, row{itemRow, k, depth})
			switch {
			case filter != "":
				walk(k, depth+1)
				if len(out) == at+1 && !strings.Contains(k.find, filter) {
					out = out[:at]
				}
			case !k.item.Branch || !open[k.item.ID] || k.within():
			case k.err != "":
				out = append(out, row{errorRow, k, depth + 1})
			case !k.loaded:
				out = append(out, row{loadingRow, k, depth + 1})
			default:
				walk(k, depth+1)
			}
		}
	}
	if root != nil {
		walk(root, 0)
	}
	return out
}

// screenKeys are the keys no action may have.
var screenKeys = []string{"q", "r", "y", "/", "?", "ctrl+c", "ctrl+i", "ctrl+m"}

// checkActions refuses actions the screen could not offer as asked. taken are
// the keys of the screen's actions.
func checkActions(actions []Action, taken map[string]bool) error {
	seen := maps.Clone(taken)
	if seen == nil {
		seen = map[string]bool{}
	}
	for _, a := range actions {
		r, size := utf8.DecodeRuneInString(a.Key)
		letter, ctrl := strings.CutPrefix(a.Key, "ctrl+")
		one := size > 0 && size == len(a.Key) && unicode.IsGraphic(r) && !unicode.IsSpace(r)
		bad := func(why string) error {
			return fmt.Errorf("action %q, key %q: %s", oneLine(a.Label), oneLine(a.Key), why)
		}
		switch {
		case slices.Contains(screenKeys, a.Key):
			return bad("the screen uses this key")
		case !one && !(ctrl && len(letter) == 1 && letter >= "a" && letter <= "z"):
			return bad("not a key an action can have")
		case seen[a.Key]:
			return bad("another action has this key")
		case (a.Run == nil) == (a.Handover == nil):
			return bad("needs one of Run and Handover")
		}
		seen[a.Key] = true
	}
	return nil
}

// loader reads one view from the source.
type loader struct {
	src    BrowseSource
	view   string
	taken  map[string]bool // keys of the screen's actions
	loaded map[string]bool // branches to load again
}

// kids loads the children of n and makes nodes of them.
func (l loader) kids(ctx context.Context, n *node) ([]*node, error) {
	items, err := l.src.Items(ctx, l.view, n.item.ID)
	if err != nil {
		return nil, err
	}
	out := make([]*node, len(items))
	for i, item := range items {
		if item.ID == "" {
			return nil, errors.New("the source gave an item with no ID")
		}
		if err := checkActions(item.Actions, l.taken); err != nil {
			return nil, err
		}
		item.Actions = slices.Clone(item.Actions)
		k := &node{item: item, title: oneLine(item.Title), status: oneLine(item.Status), parent: n}
		k.find = strings.ToLower(k.status + " " + k.title)
		out[i] = k
	}
	return out, nil
}

// tree loads n and, below it, every branch that was loaded before, so that a
// refresh replaces the view in one step.
func (l loader) tree(ctx context.Context, n *node) error {
	kids, err := l.kids(ctx, n)
	if err != nil {
		return err
	}
	n.kids, n.loaded = kids, true
	for _, k := range kids {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if k.item.Branch && l.loaded[k.item.ID] && !k.within() {
			// A branch that fails says so in its place.
			if err := l.tree(ctx, k); err != nil {
				k.err = cause(err)
			}
		}
	}
	return nil
}

// carry gives the branches of to that were not loaded the children their
// counterparts in from have by now.
func carry(from, to *node) {
	if from == nil {
		return
	}
	old := map[string]*node{}
	for _, k := range from.kids {
		if k.loaded {
			old[k.item.ID] = k
		}
	}
	for _, k := range to.kids {
		switch o := old[k.item.ID]; {
		case o == nil || !k.item.Branch || k.err != "" || k.within():
		case k.loaded:
			carry(o, k)
		default:
			k.kids, k.loaded = o.kids, true
			adopt(k)
		}
	}
}

// adopt makes n the parent of its children. A load that was running below them
// ends with the old tree, so it is forgotten and started again.
func adopt(n *node) {
	for _, k := range n.kids {
		k.parent, k.cancel = n, nil
		adopt(k)
	}
}

// branches returns the IDs of the loaded branches under n.
func branches(n *node) map[string]bool {
	out := map[string]bool{}
	var walk func(*node)
	walk = func(n *node) {
		for _, k := range n.kids {
			if k.loaded {
				out[k.item.ID] = true
				walk(k)
			}
		}
	}
	if n != nil {
		walk(n)
	}
	return out
}
