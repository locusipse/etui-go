package etui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/locusipse/etui-go/internal/text"
)

// shelf is a source held in memory. Items are keyed by "view/parent".
type shelf struct {
	mu      sync.Mutex
	index   Index
	items   map[string][]Item
	details map[string]string
	fail    map[string]error // keyed like items, or "index" or "detail/id"
	calls   []string
}

func newShelf() *shelf {
	return &shelf{
		index: Index{Views: []View{{ID: "v", Title: "Things"}, {ID: "w", Title: "Others"}}},
		items: map[string][]Item{
			"v/": {
				{ID: "a", Title: "apple", Branch: true},
				{ID: "b", Title: "banana", Status: "ripe", Tone: Good},
				{ID: "c", Title: "cherry", Tone: Bad},
			},
			"v/a": {{ID: "a1", Title: "seed"}, {ID: "a2", Title: "skin", Branch: true}},
			"w/":  {{ID: "x", Title: "xylophone"}},
		},
		details: map[string]string{"a": "about apples", "b": "about bananas", "c": "about cherries"},
		fail:    map[string]error{},
	}
}

func (s *shelf) set(key string, items ...Item) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items[key] = items
}

func (s *shelf) failOn(key string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail[key] = err
}

func (s *shelf) Index(context.Context) (Index, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.index, s.fail["index"]
}

func (s *shelf) Items(_ context.Context, view, parent string) ([]Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := view + "/" + parent
	s.calls = append(s.calls, key)
	return slices.Clone(s.items[key]), s.fail[key]
}

func (s *shelf) Detail(_ context.Context, _, id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.details[id], s.fail["detail/"+id]
}

// desk drives the browser's model with no terminal. Loads wait in jobs until
// the test runs them.
type desk struct {
	t      testing.TB
	clock  *fakeClock
	s      *browser
	jobs   []func() tea.Msg
	handed []func(context.Context, *os.File, *os.File) error
}

func newDesk(t testing.TB, src BrowseSource, width, height int) *desk {
	d := &desk{t: t, clock: newClock()}
	d.s = newBrowser(context.Background(), src, BrowseOptions{
		Title: "shelf", clock: d.clock, getenv: env(map[string]string{"NO_COLOR": "1"}),
	})
	d.s.start = func(job func() tea.Msg) { d.jobs = append(d.jobs, job) }
	d.s.hand = func(f func(context.Context, *os.File, *os.File) error) tea.Cmd {
		d.handed = append(d.handed, f)
		return nil
	}
	d.s.Init()
	d.update(tea.WindowSizeMsg{Width: width, Height: height})
	return d
}

func (d *desk) update(msg tea.Msg) bool {
	_, cmd := d.s.Update(msg)
	return cmd != nil
}

// run answers every load, and those the answers start.
func (d *desk) run() *desk {
	for len(d.jobs) > 0 {
		job := d.jobs[0]
		d.jobs = d.jobs[1:]
		d.update(job())
	}
	return d
}

var browseKeys = map[string]tea.KeyPressMsg{
	"right":     {Code: tea.KeyRight},
	"pgup":      {Code: tea.KeyPgUp},
	"home":      {Code: tea.KeyHome},
	"end":       {Code: tea.KeyEnd},
	"tab":       {Code: tea.KeyTab},
	"shift+tab": {Code: tea.KeyTab, Mod: tea.ModShift},
}

func keyMsg(k string) tea.KeyPressMsg {
	if msg, ok := browseKeys[k]; ok {
		return msg
	}
	if msg, ok := named[k]; ok {
		return msg
	}
	return tea.KeyPressMsg{Code: []rune(k)[0], Text: k}
}

// press presses keys and runs what they load.
func (d *desk) press(keys ...string) bool {
	quit := false
	for _, k := range keys {
		d.clock.advance(drawDelay)
		quit = d.update(keyMsg(k)) || quit
		d.run()
	}
	return quit
}

func (d *desk) view() string { return d.s.View().Content }

func (d *desk) want(parts ...string) {
	d.t.Helper()
	for _, p := range parts {
		if !strings.Contains(d.view(), p) {
			d.t.Errorf("no %q in:\n%s", p, d.view())
		}
	}
}

func (d *desk) wantNot(parts ...string) {
	d.t.Helper()
	for _, p := range parts {
		if strings.Contains(d.view(), p) {
			d.t.Errorf("%q in:\n%s", p, d.view())
		}
	}
}

func (d *desk) selected() string {
	if n := d.s.tab().selected(); n != nil {
		return n.item.ID
	}
	return ""
}

func (d *desk) wantSelected(id string) {
	d.t.Helper()
	if got := d.selected(); got != id {
		d.t.Errorf("selected %q, want %q:\n%s", got, id, d.view())
	}
}

func TestBrowseShowsViewsStatusAndDetail(t *testing.T) {
	d := newDesk(t, newShelf(), 100, 20)
	d.want("loading")
	d.run()
	d.want("shelf", "[Things]  Others", "> + apple", "[+ ripe] banana", "[x] cherry", "| ", "about apples")
	d.press("down")
	d.want("about bananas")
	d.wantNot("about apples", "loading")
}

func TestBrowseOpensAndClosesBranches(t *testing.T) {
	src := newShelf()
	d := newDesk(t, src, 100, 20).run()
	d.update(keyMsg("right"))
	d.want("- apple", "loading...")
	d.run()
	d.want("seed", "+ skin")
	d.press("right") // to the first child
	d.wantSelected("a1")
	d.press("left") // to the parent
	d.wantSelected("a")
	d.press("left")
	d.wantNot("seed")
	// The children are kept while the branch is closed.
	n := len(src.calls)
	d.press("right")
	d.want("seed")
	if len(src.calls) != n {
		t.Errorf("loaded again: %v", src.calls[n:])
	}
}

func TestBrowseClosingCancelsTheLoadOfABranch(t *testing.T) {
	d := newDesk(t, newShelf(), 100, 20).run()
	d.update(keyMsg("right"))
	d.update(keyMsg("left"))
	d.run() // the late answer
	d.wantNot("seed", "loading")
	d.press("right")
	d.want("seed")
}

func TestBrowseDropsALateDetail(t *testing.T) {
	d := newDesk(t, newShelf(), 100, 20).run()
	d.update(keyMsg("down"))
	d.update(keyMsg("down"))
	// The answer for bananas arrives after the one for cherries.
	late, now := d.jobs[0], d.jobs[1]
	d.jobs = nil
	d.update(now())
	d.update(late())
	d.want("about cherries")
	d.wantNot("about bananas")
}

func TestBrowseShowsErrorsAndTriesAgain(t *testing.T) {
	for key, keys := range map[string][]string{
		"index": nil, "v/": nil, "v/a": {"right"}, "detail/a": nil,
	} {
		t.Run(key, func(t *testing.T) {
			src := newShelf()
			src.failOn(key, errors.New("no\x1b[2J\nluck"))
			d := newDesk(t, src, 100, 20).run()
			d.press(keys...)
			d.want("error: no\ufffd[2J luck")
			src.failOn(key, nil)
			d.press("r")
			d.wantNot("luck")
			d.want("apple")
		})
	}
}

func TestBrowseFilters(t *testing.T) {
	d := newDesk(t, newShelf(), 100, 20).run()
	d.press("right", "left") // load the branch and close it
	d.press("/", "s", "e")
	d.want("filter > se|", "apple", "seed")
	d.wantNot("banana", "skin")
	d.press("down", "q") // "q" is text here
	d.want("No loaded item matches.")
	d.press("back")
	d.press("down")
	d.wantSelected("a1")
	d.press("enter")
	d.want("filter: se")
	d.press("esc") // clears, and keeps the selected item shown
	d.want("banana", "seed")
	d.wantSelected("a1")
}

func TestBrowseRefreshKeepsThePlace(t *testing.T) {
	src := newShelf()
	var many []Item
	for i := range 30 {
		many = append(many, Item{ID: fmt.Sprint("i", i), Title: fmt.Sprintf("item-%02d", i)})
	}
	many[3].Branch = true
	src.set("v/", many...)
	src.set("v/i3", Item{ID: "kid", Title: "child"})
	d := newDesk(t, src, 100, 12).run()
	d.press("down", "down", "down", "right")
	for range 12 {
		d.press("down")
	}
	d.wantSelected("i14")
	top := d.s.tab().rows[d.s.tab().top].n.item.ID

	// Items arrive above; the selection and the first line stay.
	src.set("v/", append([]Item{{ID: "new", Title: "newcomer"}}, many...)...)
	d.press("r")
	d.wantSelected("i14")
	if got := d.s.tab().rows[d.s.tab().top].n.item.ID; got != top {
		t.Errorf("top %q, was %q", got, top)
	}
	d.press("home", "down", "down", "down", "down")
	d.wantSelected("i3")
	d.want("child")

	// The selected item goes: the next one is selected.
	d.press("end", "up")
	d.wantSelected("i28")
	src.set("v/", append(slices.Clone(many[:28]), many[29])...)
	d.press("r")
	d.wantSelected("i29")
	// And the one before when there is no next.
	src.set("v/", many[:28]...)
	d.press("r")
	d.wantSelected("i27")
}

func TestBrowseViews(t *testing.T) {
	d := newDesk(t, newShelf(), 100, 20).run()
	d.press("down", "tab")
	d.want("[Others]", "xylophone")
	d.press("shift+tab")
	d.wantSelected("b")
}

func TestBrowseNarrowAndSmall(t *testing.T) {
	d := newDesk(t, newShelf(), 40, 12).run()
	d.wantNot("about apples", "| a")
	d.press("enter")
	d.want("about apples")
	d.wantNot("banana")
	d.press("esc")
	d.want("banana")
	d.update(tea.WindowSizeMsg{Width: 19, Height: 12})
	d.want("Window too", "small")
	d.press("down")
	d.update(tea.WindowSizeMsg{Width: 40, Height: 12})
	d.wantSelected("a")
}

func TestBrowseScrollsTheDetail(t *testing.T) {
	src := newShelf()
	var long []string
	for i := range 40 {
		long = append(long, fmt.Sprintf("line-%02d", i))
	}
	src.details["a"] = strings.Join(long, "\n")
	d := newDesk(t, src, 100, 12).run()
	d.want("line-00")
	d.press("enter", "pgdown")
	d.wantNot("line-00")
	d.press("end")
	d.want("line-39")
	d.wantSelected("a")
	d.press("r") // a refresh keeps the place
	d.want("line-39")
}

func act(key, label, confirm string, ran *int) Action {
	return Action{Key: key, Label: label, Confirm: confirm, Run: func(context.Context) (string, error) {
		*ran++
		return "done\nand\x07dusted", nil
	}}
}

func TestBrowseActions(t *testing.T) {
	src := newShelf()
	var item, whole int
	src.set("v/", Item{ID: "a", Title: "apple", Actions: []Action{act("e", "eat", "", &item)}})
	src.index.Actions = []Action{act("s", "sweep", "", &whole)}
	d := newDesk(t, src, 100, 20).run()
	d.want("e eat", "s sweep")
	d.press("?")
	d.want("e  eat", "filter the loaded items")
	d.press("esc")

	d.update(keyMsg("e"))
	d.want("running: eat")
	d.update(keyMsg("s")) // not while another runs
	d.want("eat is still running")
	calls := len(src.calls)
	d.run()
	d.want("eat: done and\ufffddusted")
	if item != 1 || whole != 0 {
		t.Errorf("ran %d, %d", item, whole)
	}
	if len(src.calls) == calls {
		t.Error("not refreshed after an action")
	}
	d.press("s")
	if whole != 1 {
		t.Errorf("screen action ran %d times", whole)
	}
}

func TestBrowseConfirm(t *testing.T) {
	src := newShelf()
	var ran int
	var long []string
	for i := range 30 {
		long = append(long, fmt.Sprintf("remove-%02d", i))
	}
	src.index.Actions = []Action{act("d", "delete", strings.Join(long, "\n"), &ran)}
	d := newDesk(t, src, 100, 14).run()
	wait := func() { d.clock.advance(armDelay) }

	d.press("y") // nothing is asked
	d.press("d")
	d.want("CONFIRM: delete", "remove-00", "read to the end")
	d.press("y") // as the question appears
	wait()
	d.press("y", "enter") // not read
	for range 6 {
		d.press("pgdown")
	}
	d.want("remove-29", "[y] do it")
	wait()
	d.press("enter")
	wait()
	repeat := keyMsg("y")
	repeat.IsRepeat = true
	d.update(repeat)
	if ran != 0 {
		t.Fatal("confirmed")
	}
	wait()
	d.press("y")
	if ran != 1 {
		t.Fatalf("ran %d times:\n%s", ran, d.view())
	}

	// Any other key takes it back.
	d.press("d")
	wait()
	d.press("n")
	d.wantNot("CONFIRM")
	wait()
	d.press("y")
	if ran != 1 {
		t.Fatal("confirmed after it was taken back")
	}
}

func TestBrowseNeverConfirmsWhatStatesNothing(t *testing.T) {
	src := newShelf()
	var ran int
	src.index.Actions = []Action{act("d", "delete", " \u200b\n", &ran)}
	d := newDesk(t, src, 100, 14).run()
	d.press("d")
	d.clock.advance(armDelay)
	d.press("y")
	d.want("nothing is stated")
	if ran != 0 {
		t.Fatal("confirmed")
	}
}

func TestBrowseRefusesActions(t *testing.T) {
	var n int
	run := act("z", "z", "", &n).Run
	for name, actions := range map[string][]Action{
		"the screen uses this key": {{Key: "q", Label: "quit all", Run: run}},
		"not a key":                {{Key: "space", Label: "s", Run: run}},
		"another action":           {{Key: "z", Label: "one", Run: run}, {Key: "z", Label: "two", Run: run}},
		"one of Run and Handover":  {{Key: "z", Label: "none"}},
	} {
		t.Run(name, func(t *testing.T) {
			screen := newShelf()
			screen.index.Actions = actions
			newDesk(t, screen, 100, 20).run().want("error:", name)
			item := newShelf()
			item.set("v/", Item{ID: "a", Title: "apple", Actions: actions})
			newDesk(t, item, 100, 20).run().want("error:", name)
		})
	}
	for _, key := range screenKeys {
		if checkActions([]Action{{Key: key, Run: run}}, nil) == nil {
			t.Errorf("%q is allowed", key)
		}
	}
	// An item's action and the screen's would be offered together.
	src := newShelf()
	src.index.Actions = []Action{act("z", "all", "", &n)}
	src.set("v/", Item{ID: "a", Title: "apple", Actions: []Action{act("z", "one", "", &n)}})
	newDesk(t, src, 100, 20).run().want("another action")
}

func TestBrowseHandover(t *testing.T) {
	src := newShelf()
	src.index.Actions = []Action{{Key: "o", Label: "open", Handover: func(context.Context, *os.File, *os.File) error { return nil }}}
	d := newDesk(t, src, 100, 20).run()
	d.press("o")
	if len(d.handed) != 1 {
		t.Fatalf("handed %d times", len(d.handed))
	}
	if d.press("q", "o") || len(d.handed) != 1 {
		t.Error("keys taken while the terminal was away")
	}
	d.update(handedMsg{err: errors.New("gone")})
	d.run().want("open failed: gone")
	if d.press("q") {
		t.Error("left on a key typed as the screen came back")
	}
	d.press("o")
	if len(d.handed) != 1 {
		t.Error("acted on a key typed as the screen came back")
	}
	d.clock.advance(armDelay)
	if !d.press("q") {
		t.Error("q does not leave")
	}
}

func TestBrowseALoopingTreeIsNotFollowed(t *testing.T) {
	src := newShelf()
	src.set("v/a", Item{ID: "a", Title: "again", Branch: true})
	d := newDesk(t, src, 100, 20).run()
	d.press("right", "right", "right", "r")
	d.want("again")
}

func TestBrowseManyItems(t *testing.T) {
	src := newShelf()
	many := make([]Item, 10000)
	for i := range many {
		many[i] = Item{ID: fmt.Sprint(i), Title: fmt.Sprintf("item-%05d", i)}
	}
	src.set("v/", many...)
	d := newDesk(t, src, 100, 30).run()
	d.press("end")
	d.wantSelected("9999")
	d.want("item-09999")
	d.wantNot("item-00000")
	d.press("pgup")
	d.press("home")
	d.want("item-00000")
	if n := strings.Count(d.view(), "item-"); n > 30 {
		t.Errorf("%d titles drawn", n)
	}
}

func BenchmarkBrowseMove(b *testing.B) {
	src := newShelf()
	many := make([]Item, 10000)
	for i := range many {
		many[i] = Item{ID: fmt.Sprint(i), Title: fmt.Sprintf("item-%05d", i)}
	}
	src.set("v/", many...)
	d := newDesk(b, src, 100, 30).run()
	for b.Loop() {
		d.update(keyMsg("down"))
		d.jobs = d.jobs[:0]
	}
}

// Whatever the source says and whatever the window, no line is wider than the
// window, nothing is drawn below it and no control character is written.
func FuzzBrowseStaysInTheWindow(f *testing.F) {
	f.Add("plain title", "status", "detail", 80, 24, "")
	f.Add("世界世界世界世界世界世界世界世界", "👩‍💻🇯🇵", "e\u0301e\u0301\u0301 世界🙂\n\ttab", 20, 6, "/世")
	f.Add("\x1b]0;x\x07\r\n\u202e", "\x1b[31m", "\x9b2J\u2028", 100, 8, "d")
	f.Add(strings.Repeat("長", 300), strings.Repeat("x", 100), strings.Repeat("y ", 500), 33, 7, "? ")
	f.Fuzz(func(t *testing.T, title, status, body string, width, height int, keys string) {
		width, height = max(0, width%200), max(0, height%50)
		src := newShelf()
		var n int
		src.index.Views = []View{{ID: "v", Title: title}, {ID: "w", Title: status}}
		src.index.Actions = []Action{act("d", title, body, &n)}
		src.set("v/", Item{ID: "a", Title: title, Status: status, Tone: Attention, Branch: true})
		src.set("v/a", Item{ID: "b", Title: status + title, Status: title, Branch: true})
		src.details["a"] = body
		src.failOn("v/b", errors.New(title))
		d := newDesk(t, src, width, height)
		check := func() {
			lines := strings.Split(d.view(), "\n")
			if len(lines) > max(height, 1) {
				t.Errorf("%d lines in a window of %d", len(lines), height)
			}
			for _, line := range lines {
				if max(ansi.StringWidth(line), ansi.StringWidthWc(line)) > width {
					t.Errorf("width %d: %q", width, line)
				}
				if text.Clean(line) != line {
					t.Errorf("not clean: %q", line)
				}
			}
		}
		check()
		d.run()
		check()
		script := []string{"right", "down", "right", "down", "enter", "down", "esc", "tab", "tab", "d", "esc", "/", "a", "enter"}
		for _, r := range keys[:min(len(keys), 8)] {
			script = append(script, string(r))
		}
		for _, k := range script {
			d.clock.advance(armDelay)
			d.press(k)
			check()
		}
	})
}

// land answers one waiting load, leaving the others to wait.
func (d *desk) land(i int) {
	job := d.jobs[i]
	d.jobs = slices.Delete(d.jobs, i, i+1)
	d.update(job())
}

func TestBrowseKeepsWhatIsOpenedDuringARefresh(t *testing.T) {
	src := newShelf()
	src.set("v/a2", Item{ID: "deep", Title: "pip"})
	d := newDesk(t, src, 100, 20).run()
	d.update(keyMsg("r"))     // jobs: the refresh
	d.update(keyMsg("right")) // then the branch
	d.land(len(d.jobs) - 1)
	d.update(keyMsg("down"))
	d.update(keyMsg("down"))
	d.wantSelected("a2")
	d.update(keyMsg("right")) // still loading when the refresh lands
	d.land(0)
	d.wantSelected("a2")
	d.run()
	d.want("seed", "pip")
	d.wantNot("loading")
	d.wantSelected("a2")
	d.press("right")
	d.wantSelected("deep")
}

func manyItems(n int) []Item {
	out := make([]Item, n)
	for i := range out {
		out[i] = Item{ID: fmt.Sprint("i", i), Title: fmt.Sprintf("item-%02d", i)}
	}
	return out
}

func TestBrowseSelectsTheNearestWhenSeveralGo(t *testing.T) {
	src := newShelf()
	many := manyItems(100)
	src.set("v/", many...)
	d := newDesk(t, src, 100, 20).run()
	for range 10 {
		d.press("down")
	}
	d.wantSelected("i10")
	src.set("v/", append(slices.Clone(many[:10]), many[90:]...)...)
	d.press("r")
	d.wantSelected("i9")
}

func TestBrowseReturnsToALostItem(t *testing.T) {
	t.Run("a filter that matches nothing", func(t *testing.T) {
		src := newShelf()
		src.set("v/", manyItems(100)...)
		d := newDesk(t, src, 100, 20).run()
		d.press("end", "up", "/", "z", "z", "esc")
		d.wantSelected("i98")
	})
	t.Run("in a closed branch", func(t *testing.T) {
		d := newDesk(t, newShelf(), 100, 20).run()
		d.press("right", "left", "/", "s", "e", "down")
		d.wantSelected("a1")
		d.press("z", "esc")
		d.wantSelected("a1")
	})
	t.Run("a branch that failed and is tried again", func(t *testing.T) {
		src := newShelf()
		d := newDesk(t, src, 100, 20).run()
		d.press("right", "down")
		d.wantSelected("a1")
		src.failOn("v/a", errors.New("away"))
		d.press("r")
		d.want("error: away")
		src.failOn("v/a", nil)
		d.press("r")
		d.wantSelected("a1")
	})
	t.Run("not once the person has moved", func(t *testing.T) {
		src := newShelf()
		d := newDesk(t, src, 100, 20).run()
		d.press("right", "down")
		src.failOn("v/a", errors.New("away"))
		d.press("r", "down")
		moved := d.selected()
		src.failOn("v/a", nil)
		d.press("r")
		d.wantSelected(moved)
	})
}

func TestBrowseTakesBackAConfirmationThatDoesNotFit(t *testing.T) {
	src := newShelf()
	var ran int
	src.index.Actions = []Action{act("a", "add", "", &ran), act("d", "delete", "all of it", &ran)}
	d := newDesk(t, src, 40, 6).run()
	d.press("d")
	d.want("too small to confirm", "esc cancel")
	d.clock.advance(armDelay)
	d.press("y", "enter")
	d.want("too small to confirm")
	d.press("esc")
	d.wantNot("confirm")
	if ran != 0 {
		t.Fatal("confirmed")
	}
	// A notice does not take the room of a confirmation.
	d.update(tea.WindowSizeMsg{Width: 60, Height: 8})
	d.press("a")
	d.want("add: done")
	d.press("d")
	d.want("all of it", "[y] do it")
	d.wantNot("add: done")
}

func TestBrowseShowsAllOfAConfirmationWithJoinedEmoji(t *testing.T) {
	src := newShelf()
	var ran int
	family := strings.Repeat("\U0001F468\u200d\U0001F469\u200d\U0001F467\u200d\U0001F466", 2)
	src.index.Actions = []Action{act("d", "delete",
		"Remove "+family+" of the family and all under it, except NOTHING-AT-ALL. Go.", &ran)}
	d := newDesk(t, src, 100, 20).run()
	d.press("d")
	d.want("NOTHING-AT-ALL", "Go.")
	for _, line := range strings.Split(d.view(), "\n") {
		if ansi.StringWidthWc(line) > 100 {
			t.Errorf("cut by the renderer: %q", line)
		}
	}
}

func TestBrowseLeavesASmallWindowWhileFiltering(t *testing.T) {
	d := newDesk(t, newShelf(), 40, 12).run()
	d.press("/")
	d.update(tea.WindowSizeMsg{Width: 15, Height: 5})
	if !d.press("q") {
		t.Error("q does not leave")
	}
}

// Enter in the filter chooses the match: clearing the filter keeps it, and the
// next action is the match's.
func TestBrowseKeptFilterKeepsTheMatch(t *testing.T) {
	src := newShelf()
	var first, match int
	src.set("v/",
		Item{ID: "a", Title: "apple", Actions: []Action{act("e", "eat", "", &first)}},
		Item{ID: "c", Title: "cherry", Actions: []Action{act("e", "eat", "", &match)}})
	d := newDesk(t, src, 100, 20).run()
	d.press("/", "c", "h", "enter")
	d.wantSelected("c")
	d.press("esc")
	d.wantSelected("c")
	d.want("about cherries", "apple")
	d.press("e")
	if first != 0 || match != 1 {
		t.Errorf("ran %d, %d", first, match)
	}
}

// Esc while the filter is still typed gives it up, and the selection with it.
func TestBrowseAbandonedFilterReturns(t *testing.T) {
	d := newDesk(t, newShelf(), 100, 20).run()
	d.press("/", "c", "h")
	d.wantSelected("c")
	d.press("esc")
	d.wantSelected("a")
}

func TestBrowseKeepsTheDetailPlaceOverAFailedRefresh(t *testing.T) {
	for _, key := range []string{"index", "v/"} {
		t.Run(key, func(t *testing.T) {
			src := newShelf()
			var long []string
			for i := range 40 {
				long = append(long, fmt.Sprintf("line-%02d", i))
			}
			src.details["a"] = strings.Join(long, "\n")
			d := newDesk(t, src, 40, 12).run()
			d.press("enter", "down", "down", "down")
			src.failOn(key, errors.New("no luck"))
			d.press("r")
			d.want("no luck")
			d.press("down", "pgdown") // nothing shown to scroll
			src.failOn(key, nil)
			d.press("r")
			d.want("line-03")
			d.wantNot("line-02", "banana")
			d.wantSelected("a")
		})
	}
}

func TestBrowseFilterStartsFromWhatIsSelectedNow(t *testing.T) {
	for _, typed := range []string{"zz", "fig"} {
		src := newShelf()
		fig := Item{ID: "f", Title: "fig"}
		src.set("v/", append(src.items["v/"], fig)...)
		d := newDesk(t, src, 100, 30).run()
		d.press("down")
		d.wantSelected("b")
		src.set("v/", Item{ID: "a", Title: "apple"}, Item{ID: "c", Title: "cherry"}, fig)
		d.press("r")
		d.wantSelected("c")
		d.press("/")
		for _, k := range typed {
			d.press(string(k))
		}
		d.press("esc")
		d.wantSelected("c")
	}
}

func TestBrowseKeysLeaveItemsUnderAnErrorAlone(t *testing.T) {
	for _, key := range []string{"index", "v/"} {
		src := newShelf()
		d := newDesk(t, src, 100, 30).run()
		d.press("right", "down")
		d.wantSelected("a1")
		src.failOn(key, errors.New("away"))
		d.press("r", "left", "right", "enter", "/", "down")
		src.failOn(key, nil)
		d.press("r")
		d.wantSelected("a1")
		if d.s.reading || d.s.typing {
			t.Errorf("%s: a key acted on what the error covered", key)
		}
	}
}

func TestBrowseRightOpensABranchThatWasFound(t *testing.T) {
	d := newDesk(t, newShelf(), 100, 30).run()
	d.press("/", "a", "p", "p", "enter", "right")
	d.wantSelected("a")
	d.want("seed", "banana")
	d.wantNot("filter:")
}
