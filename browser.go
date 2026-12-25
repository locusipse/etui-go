package etui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/locusipse/etui-go/internal/look"
	"github.com/locusipse/etui-go/internal/text"
)

// The browser screen's state and keys.

// What the source and the actions answer. ctx is the load's: an answer whose
// ctx is done is no longer wanted and is dropped. An error is made text by the
// job, so that the source's code does not run on the drawing loop; empty means
// none.
type (
	// listedMsg is a view's tree, with the index when that was asked for.
	listedMsg struct {
		ctx      context.Context
		index    *Index
		indexErr string
		view     string
		root     *node
		err      string
	}
	branchMsg struct {
		ctx  context.Context
		t    *tab
		n    *node
		kids []*node
		err  string
	}
	detailMsg struct {
		ctx  context.Context
		text string
		err  string
	}
	doneMsg struct {
		line string
		err  string
	}
	handedMsg struct{ err error }
)

// tab is a view and where the person is in it.
type tab struct {
	view   View
	title  string
	root   *node           // nil until loaded
	open   map[string]bool // open branches
	filter editor
	rows   []row
	cur    int // the selected row
	// lost is the item that was selected before its row went: it is selected
	// again when the row is back, unless the person has done something since.
	lost   *node
	top    int // the first row on the screen
	err    string
	stale  bool               // to be loaded again when shown
	ctx    context.Context    // of the loads of branches of root
	cancel context.CancelFunc // ends them
}

// selected returns the selected item, or nil.
func (t *tab) selected() *node {
	if t.cur < len(t.rows) && t.rows[t.cur].kind == itemRow {
		return t.rows[t.cur].n
	}
	return nil
}

// move selects the item by items away, or the last there is in that direction.
func (t *tab) move(by int) {
	step := 1
	if by < 0 {
		step, by = -1, -by
	}
	for i := t.cur + step; by > 0 && i >= 0 && i < len(t.rows); i += step {
		if t.rows[i].kind == itemRow {
			t.cur = i
			by--
		}
	}
}

// detail is the text of the selected item.
type detail struct {
	view, id string // whose it is; empty when nothing is selected
	text     string // clean
	lines    []string
	pager
	ctx     context.Context
	cancel  context.CancelFunc
	loading bool
	stale   bool // load again, keeping what is shown meanwhile
	err     string
}

// confirm is an action that waits for "y".
type confirm struct {
	action Action
	pager
	shown   bool // the window shows it
	shownAt time.Time
}

// browser is the browser screen's model. Bubble Tea calls it from one
// goroutine; everything slow goes through start.
type browser struct {
	base  context.Context
	src   BrowseSource
	look  look.Look
	clock clock
	title string
	start func(job func() tea.Msg) // runs job off the drawing loop
	hand  func(func(context.Context, *os.File, *os.File) error) tea.Cmd

	width, height int
	frame         int
	view          string
	roomy         bool // the window is large enough

	tabs      []*tab
	at        int      // the current tab
	actions   []Action // of the whole screen
	needIndex bool
	indexErr  string
	loading   context.CancelFunc // of the load of a view; nil when none runs
	detail    detail

	typing  bool // keys go into the filter
	reading bool // keys scroll the detail
	help    bool
	helpAt  pager
	confirm *confirm
	running string // the action whose function runs
	handing string // the action that has the terminal
	broken  error  // a handover panicked
	notice  string
	failed  bool      // notice says that something failed
	since   time.Time // the terminal last came back from a handover
	left    bool
	// Lines on the screen, what pgup and pgdn move by.
	listPage int
	textPage int // of the detail, the confirmation or the help
}

func newBrowser(ctx context.Context, src BrowseSource, opts BrowseOptions) *browser {
	return &browser{
		base:      ctx,
		src:       src,
		look:      look.Look{Colour: opts.getenv("NO_COLOR") == ""},
		clock:     opts.clock,
		title:     oneLine(opts.Title),
		needIndex: true,
	}
}

// Init implements tea.Model.
func (s *browser) Init() tea.Cmd {
	s.load()
	return nil
}

// View implements tea.Model.
func (s *browser) View() tea.View {
	v := tea.NewView(s.view)
	v.AltScreen = true
	return v
}

// Update implements tea.Model.
func (s *browser) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.width, s.height = msg.Width, msg.Height
		if s.broken != nil {
			// The size is read again as the terminal comes back.
			cmd = tea.Quit
		}
	case tickMsg:
		s.frame++
	case listedMsg:
		s.listed(msg)
	case branchMsg:
		s.branch(msg)
	case detailMsg:
		s.detailed(msg)
	case doneMsg:
		label := s.running
		s.running = ""
		switch {
		case msg.err != "":
			s.say(label+" failed: "+msg.err, true)
		case msg.line != "":
			s.say(label+": "+msg.line, false)
		default:
			s.say(label+": done", false)
		}
		s.refresh()
	case handedMsg:
		if s.broken != nil {
			break // keys stay ignored until the screen has ended
		}
		if msg.err != nil {
			s.say(s.handing+" failed: "+why(msg.err), true)
		}
		s.handing = ""
		s.since = s.clock.Now() // what was typed for the other program
		s.refresh()
	case tea.PasteMsg:
		if t := s.tab(); !s.left && s.roomy && s.typing && t != nil {
			t.filter.insert(msg.Content)
			s.reflow(t)
		}
	case tea.KeyPressMsg:
		if !s.left {
			cmd = s.key(msg)
		}
	}
	s.sync()
	s.view = s.compose()
	return s, cmd
}

// why is an error of the source as it is shown, or empty for none. It calls the
// error's method, so it runs where a panic of the source is caught.
func why(err error) string {
	if err == nil {
		return ""
	}
	if s := oneLine(err.Error()); s != "" {
		return s
	}
	return "no reason given"
}

func (s *browser) say(line string, failed bool) {
	s.notice, s.failed = oneLine(line), failed
}

func (s *browser) tab() *tab {
	if s.at < len(s.tabs) {
		return s.tabs[s.at]
	}
	return nil
}

func (s *browser) screenTaken() map[string]bool {
	taken := map[string]bool{}
	for _, a := range s.actions {
		taken[a.Key] = true
	}
	return taken
}

// load reads the current view, and the index first when that is due. A load
// still running is no longer wanted.
func (s *browser) load() {
	s.stopLoading()
	ctx, cancel := context.WithCancel(s.base)
	s.loading = cancel

	// The job runs beside the drawing loop: it gets copies.
	want, pos, needIndex, src := "", s.at, s.needIndex, s.src
	loaded := map[string]map[string]bool{}
	for _, t := range s.tabs {
		loaded[t.view.ID] = branches(t.root)
	}
	if t := s.tab(); t != nil {
		want = t.view.ID
	}
	taken := s.screenTaken()
	s.start(func() tea.Msg {
		msg := listedMsg{ctx: ctx, view: want}
		if needIndex {
			ix, err := src.Index(ctx)
			if err == nil {
				err = checkIndex(ix)
			}
			if err != nil {
				msg.indexErr = why(err)
				return msg
			}
			ix.Views, ix.Actions = slices.Clone(ix.Views), slices.Clone(ix.Actions)
			msg.index, msg.view, taken = &ix, "", map[string]bool{}
			for _, a := range ix.Actions {
				taken[a.Key] = true
			}
			if n := len(ix.Views); n > 0 {
				msg.view = ix.Views[min(pos, n-1)].ID
				if slices.ContainsFunc(ix.Views, func(v View) bool { return v.ID == want }) {
					msg.view = want
				}
			}
		}
		if msg.view == "" || ctx.Err() != nil {
			return msg
		}
		root := &node{}
		l := loader{src: src, view: msg.view, taken: taken, loaded: loaded[msg.view]}
		if msg.err = why(l.tree(ctx, root)); msg.err == "" {
			msg.root = root
		}
		return msg
	})
}

func (s *browser) stopLoading() {
	if s.loading != nil {
		s.loading()
		s.loading = nil
	}
}

func checkIndex(ix Index) error {
	seen := map[string]bool{}
	for _, v := range ix.Views {
		if v.ID == "" || seen[v.ID] {
			return errors.New("the source gave a view with no ID or an ID used twice")
		}
		seen[v.ID] = true
	}
	return checkActions(ix.Actions, nil)
}

func (s *browser) listed(msg listedMsg) {
	if msg.ctx.Err() != nil {
		return
	}
	s.stopLoading()
	if msg.indexErr != "" {
		s.indexErr = msg.indexErr
		return
	}
	if msg.index != nil {
		s.index(*msg.index, msg.view)
	}
	t := s.tab()
	if t == nil || t.view.ID != msg.view {
		return
	}
	t.stale = false
	if msg.err != "" {
		t.err = msg.err // what was there is kept for the next try
		return
	}
	if t.cancel != nil {
		t.cancel()
	}
	t.ctx, t.cancel = context.WithCancel(s.base)
	// What was opened while this load ran is not in it.
	carry(t.root, msg.root)
	t.err, t.root = "", msg.root
	s.reflow(t)
	s.detail.stale = true
}

// index replaces the views, keeping what is known of those that stay.
func (s *browser) index(ix Index, current string) {
	s.needIndex, s.indexErr, s.actions = false, "", ix.Actions
	old := map[string]*tab{}
	for _, t := range s.tabs {
		old[t.view.ID] = t
	}
	was := s.tab()
	s.tabs, s.at = nil, 0
	for i, v := range ix.Views {
		t := old[v.ID]
		if t == nil {
			t = &tab{open: map[string]bool{}}
		}
		delete(old, v.ID)
		t.view, t.title, t.stale = v, oneLine(v.Title), true
		s.tabs = append(s.tabs, t)
		if v.ID == current {
			s.at = i
		}
	}
	for _, t := range old {
		if t.cancel != nil {
			t.cancel()
		}
	}
	if was != nil && was != s.tab() {
		s.reading, s.typing = false, false
	}
}

// refresh loads everything that is shown again. Other views are loaded when
// they are shown.
func (s *browser) refresh() {
	s.needIndex = true
	for _, t := range s.tabs {
		t.stale = true
	}
	s.load()
}

func (s *browser) show(at int) {
	s.at, s.reading, s.typing = at, false, false
	if t := s.tab(); s.needIndex || t.stale || t.root == nil {
		s.load()
	} else {
		s.stopLoading()
	}
}

// reflow makes the rows of a view again. The selection and the first row on
// the screen stay with their items; a selected item that has gone leaves the
// selection on the nearest that is still there.
func (s *browser) reflow(t *tab) {
	old, was, sel := t.rows, t.cur, t.selected()
	top := ""
	if t.top < len(old) {
		top = old[t.top].n.item.ID
	}
	t.rows = rows(t.root, t.open, strings.ToLower(t.filter.String()))

	at := map[string]int{}
	cur := -1
	for i, r := range t.rows {
		if r.kind != itemRow {
			continue
		}
		if _, ok := at[r.n.item.ID]; !ok {
			at[r.n.item.ID] = i
		}
		if r.n == sel {
			cur = i
		}
	}
	if sel != nil && t.lost == nil {
		if _, ok := at[sel.item.ID]; !ok {
			t.lost = sel
		}
	}
	if t.lost != nil {
		if i, ok := at[t.lost.item.ID]; ok {
			cur, t.lost = i, nil
		}
	}
	// near tries the item of an old row.
	near := func(i int) {
		if cur < 0 && i >= 0 && i < len(old) && old[i].kind == itemRow {
			if j, ok := at[old[i].n.item.ID]; ok {
				cur = j
			}
		}
	}
	// Outwards from the old row; the one after wins a tie.
	for d := 0; cur < 0 && d < len(old); d++ {
		near(was + d)
		near(was - d)
	}
	t.cur = max(cur, 0)
	if i, ok := at[top]; ok {
		t.top = i
	}

	for _, r := range t.rows {
		if r.kind == loadingRow && r.n.cancel == nil {
			s.fetch(t, r.n)
		}
	}
}

// fetch loads the children of a branch that has been opened.
func (s *browser) fetch(t *tab, n *node) {
	ctx, cancel := context.WithCancel(t.ctx)
	n.cancel = cancel
	l := loader{src: s.src, view: t.view.ID, taken: s.screenTaken()}
	s.start(func() tea.Msg {
		kids, err := l.kids(ctx, n)
		return branchMsg{ctx: ctx, t: t, n: n, kids: kids, err: why(err)}
	})
}

func (s *browser) branch(msg branchMsg) {
	if msg.ctx.Err() != nil {
		return
	}
	msg.n.cancel()
	msg.n.cancel = nil
	if msg.err != "" {
		msg.n.err = msg.err
	} else {
		msg.n.kids, msg.n.loaded = msg.kids, true
	}
	s.reflow(msg.t)
}

// sync loads the detail of the item that is now selected.
func (s *browser) sync() {
	view, id := "", ""
	t := s.tab()
	switch {
	case s.indexErr != "" || t != nil && t.err != "" && t.view.ID == s.detail.view:
		// An error stands where the content was: the detail and the place in
		// it wait for the next try.
		return
	case t != nil && t.err == "":
		if n := t.selected(); n != nil {
			view, id = t.view.ID, n.item.ID
		}
	}
	d := &s.detail
	if view != d.view || id != d.id {
		if d.cancel != nil {
			d.cancel()
		}
		*d = detail{view: view, id: id, stale: true}
		if id == "" {
			s.reading = false
		}
	}
	stale := d.stale
	d.stale = false
	if !stale || id == "" {
		return
	}
	if d.cancel != nil {
		d.cancel()
	}
	ctx, cancel := context.WithCancel(s.base)
	d.ctx, d.cancel, d.loading = ctx, cancel, true
	src := s.src
	s.start(func() tea.Msg {
		v, err := src.Detail(ctx, view, id)
		return detailMsg{ctx: ctx, text: strings.TrimRight(text.Clean(v), "\n"), err: why(err)}
	})
}

func (s *browser) detailed(msg detailMsg) {
	d := &s.detail
	if msg.ctx != d.ctx || msg.ctx.Err() != nil {
		return
	}
	d.cancel()
	d.loading, d.err, d.lines = false, "", nil
	if msg.err != "" {
		d.text, d.err = "", msg.err
	} else {
		d.text = msg.text
	}
}

// key handles a key press.
func (s *browser) key(k tea.KeyPressMsg) tea.Cmd {
	if s.handing != "" {
		return nil
	}
	name := k.String()
	// Just after a handover, keys may have been meant for what had the
	// terminal: they neither quit nor act.
	stray := !quiet(s.clock.Now(), &s.since)
	// A window too small shows no filter being typed, and takes "q" to leave.
	if name == "ctrl+c" || name == "q" && !stray && (!s.typing || !s.roomy) {
		s.left = true
		return tea.Quit
	}
	if !s.roomy {
		return nil
	}
	t := s.tab()
	switch {
	case s.confirm != nil:
		return s.confirmKey(k)
	case s.help:
		s.helpKey(name)
		return nil
	case s.typing && t != nil:
		s.filterKey(t, k)
		return nil
	}

	switch name {
	case "?":
		s.help, s.helpAt = true, pager{}
	case "r":
		s.refresh()
	case "tab", "shift+tab":
		if n := len(s.tabs); n > 1 {
			step := 1
			if name == "shift+tab" {
				step = n - 1
			}
			s.show((s.at + step) % n)
		}
	case "/":
		if !s.covered(t) && t.root != nil {
			s.typing, s.reading = true, false
			if t.selected() != nil {
				t.lost = nil // giving the filter up returns here
			}
		}
	case "esc":
		switch {
		case s.reading:
			s.reading = false
		case t != nil && len(t.filter.value) > 0:
			s.unfilter(t)
		default:
			s.notice = ""
		}
	case "up", "down", "pgup", "pgdown", "home", "end":
		s.moveKey(t, name)
	case "enter":
		if !s.covered(t) && t.selected() != nil {
			s.reading, t.lost = true, nil
		}
	case "right", "left":
		s.branchKey(t, name)
	default:
		if a, ok := s.action(name); ok && !stray {
			return s.ask(a)
		}
	}
	return nil
}

// covered reports whether the view's items are not on the screen: there is no
// view, or an error stands in their place. Keys then leave them alone.
func (s *browser) covered(t *tab) bool {
	return t == nil || t.err != "" || s.indexErr != ""
}

func (s *browser) moveKey(t *tab, name string) {
	if s.covered(t) {
		return
	}
	if s.reading {
		step := map[string]int{"up": -1, "down": 1, "pgup": -max(s.textPage, 1), "pgdown": max(s.textPage, 1),
			"home": -len(s.detail.lines), "end": len(s.detail.lines)}[name]
		s.detail.move(s.clock.Now(), step, false)
		return
	}
	if t.selected() != nil {
		t.lost = nil
	}
	t.move(map[string]int{"up": -1, "down": 1, "pgup": -max(s.listPage, 1), "pgdown": max(s.listPage, 1),
		"home": -len(t.rows), "end": len(t.rows)}[name])
}

// branchKey opens, closes and walks a tree.
func (s *browser) branchKey(t *tab, name string) {
	if s.covered(t) {
		return
	}
	if s.reading {
		if name == "left" {
			s.reading = false
		}
		return
	}
	n := t.selected()
	if n == nil {
		return
	}
	t.lost = nil
	id, filtered := n.item.ID, len(t.filter.value) > 0
	branch := n.item.Branch && !n.within()
	if name == "right" {
		switch {
		case !branch:
			s.reading = true
		case !filtered && (!t.open[id] || n.err != ""):
			t.open[id], n.err = true, ""
			s.reflow(t)
		case t.cur+1 < len(t.rows) && t.rows[t.cur+1].depth > t.rows[t.cur].depth:
			t.move(1)
		case filtered:
			// A filter shows only what is loaded and matches, so it ends for
			// the branch to be opened.
			t.open[id], n.err = true, ""
			s.unfilter(t)
		}
		return
	}
	switch {
	case !filtered && branch && t.open[id]:
		delete(t.open, id)
		if n.cancel != nil { // moving on
			n.cancel()
			n.cancel = nil
		}
		n.err = ""
		s.reflow(t)
	case n.parent.parent != nil:
		if i := slices.IndexFunc(t.rows, func(r row) bool { return r.kind == itemRow && r.n == n.parent }); i >= 0 {
			t.cur = i
		}
	}
}

func (s *browser) filterKey(t *tab, k tea.KeyPressMsg) {
	switch name := k.String(); name {
	case "enter":
		s.typing = false
		if t.selected() != nil {
			t.lost = nil // the match is the person's choice
		}
	case "esc":
		s.typing = false
		s.unfilter(t)
	case "up", "down", "pgup", "pgdown":
		s.moveKey(t, name)
	default:
		before := t.filter.String()
		t.filter.key(k)
		switch after := t.filter.String(); {
		case after == before:
		case after == "":
			s.unfilter(t)
		default:
			s.reflow(t)
		}
	}
}

// unfilter clears the filter and opens what is needed to keep the selected
// item on the screen.
func (s *browser) unfilter(t *tab) {
	n := t.selected()
	if t.lost != nil {
		n = t.lost
	}
	if n != nil {
		for p := n.parent; p.parent != nil; p = p.parent {
			t.open[p.item.ID] = true
		}
	}
	t.filter = editor{}
	s.reflow(t)
}

// offered are the actions of the selected item and of the screen.
func (s *browser) offered() []Action {
	var out []Action
	if t := s.tab(); !s.covered(t) {
		if n := t.selected(); n != nil {
			out = append(out, n.item.Actions...)
		}
	}
	return append(out, s.actions...)
}

func (s *browser) action(key string) (Action, bool) {
	for _, a := range s.offered() {
		if a.Key == key {
			return a, true
		}
	}
	return Action{}, false
}

// ask runs an action, or first shows what it will do.
func (s *browser) ask(a Action) tea.Cmd {
	if t := s.tab(); t != nil && t.selected() != nil {
		t.lost = nil
	}
	if s.running != "" {
		s.say(fmt.Sprintf("Not started: %s is still running.", s.running), true)
		return nil
	}
	if a.Confirm != "" {
		s.confirm = &confirm{action: a}
		return nil
	}
	return s.do(a)
}

func (s *browser) do(a Action) tea.Cmd {
	s.notice, s.reading = "", false
	if a.Handover != nil {
		s.handing = oneLine(a.Label)
		return s.hand(a.Handover)
	}
	s.running = oneLine(a.Label)
	ctx := s.base
	s.start(func() tea.Msg {
		line, err := a.Run(ctx)
		return doneMsg{line: line, err: why(err)}
	})
	return nil
}

// confirmKey follows the run screen's approvals: the text is read to its end,
// and then "y". Enter does nothing, and any other key takes the action back.
func (s *browser) confirmKey(k tea.KeyPressMsg) tea.Cmd {
	c, name, now := s.confirm, k.String(), s.clock.Now()
	switch name {
	case "up", "down", "pgup", "pgdown":
		if c.shown {
			step := map[string]int{"up": -1, "down": 1, "pgup": -max(s.textPage, 1), "pgdown": max(s.textPage, 1)}[name]
			c.move(now, step, true)
		}
		return nil
	}
	if !c.shown {
		// Nothing can be agreed to, and it can still be taken back.
		if name != "y" && name != "enter" {
			s.confirm = nil
		}
		return nil
	}
	if !quiet(now, &c.shownAt) {
		return nil
	}
	switch {
	case name == "y" && c.read && !k.IsRepeat:
		s.confirm = nil
		return s.do(c.action)
	case name != "y" && name != "enter":
		s.confirm = nil
	}
	return nil
}

func (s *browser) helpKey(name string) {
	step := map[string]int{"up": -1, "down": 1, "pgup": -max(s.textPage, 1), "pgdown": max(s.textPage, 1)}
	switch {
	case name == "esc" || name == "?":
		s.help = false
	case step[name] != 0:
		s.helpAt.move(s.clock.Now(), step[name], false)
	}
}
