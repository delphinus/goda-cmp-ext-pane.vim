// Package pane is a source "pane" for goda-cmp.vim that completes the words
// shown in the other panes (windows) of the terminal: kitty or WezTerm.
//
// kitty is asked through its remote control socket ($KITTY_LISTEN_ON): the
// list of the windows and the text of each one, with no process started.
// WezTerm is asked with `wezterm cli`. What is fetched is used for a short
// while (Params.CacheDuration), as a source is asked again on each keystroke.
//
// The source runs in the process of goda-cmp, so none of this stops the
// editor. A source written in Lua that runs a command for each pane stops
// the main loop of Neovim for a few milliseconds each time on macOS.
package pane

import (
	"context"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Shougo/goda-cmp.vim/cmp"
	"github.com/Shougo/goda.vim/sdk"
)

// Params configures the source.
type Params struct {
	// AllTabs takes the panes of the other tabs too (default true).
	AllTabs *bool
	// AllWindows takes the panes of the other OS windows too (default
	// true).
	AllWindows *bool
	// CacheDuration is how long what is fetched is used (default two
	// seconds).
	CacheDuration time.Duration
	// Timeout bounds a fetch of the panes (default three seconds).
	Timeout time.Duration
	// WezTermCommand is the command of WezTerm (default "wezterm").
	WezTermCommand string
}

// Pane is a pane of the terminal: a window of kitty. Win is the OS window.
type Pane struct {
	ID, Tab, Win string
}

// backend asks a terminal for its panes and their text.
type backend interface {
	panes(ctx context.Context) ([]Pane, error)
	text(ctx context.Context, id string) (string, error)
}

type content struct {
	pane Pane
	text string
}

type source struct {
	p       Params
	b       backend
	current string

	mu       sync.Mutex
	contents []content
	at       time.Time
	loading  chan struct{}
}

// New returns the source "pane". The terminal is found by the environment:
// $KITTY_WINDOW_ID and $KITTY_LISTEN_ON for kitty, $WEZTERM_PANE for
// WezTerm. Without one, the source gives nothing.
func New(p Params) cmp.Source {
	if p.AllTabs == nil {
		p.AllTabs = new(true)
	}
	if p.AllWindows == nil {
		p.AllWindows = new(true)
	}
	if p.CacheDuration <= 0 {
		p.CacheDuration = 2 * time.Second
	}
	if p.Timeout <= 0 {
		p.Timeout = 3 * time.Second
	}
	if p.WezTermCommand == "" {
		p.WezTermCommand = "wezterm"
	}
	s := &source{p: p}
	// kitty first: kitty started from a shell of WezTerm inherits
	// WEZTERM_*, so both may be set.
	if id := os.Getenv("KITTY_WINDOW_ID"); id != "" {
		if k, ok := newKitty(os.Getenv("KITTY_LISTEN_ON")); ok {
			s.b, s.current = k, id
		}
	}
	if s.b == nil {
		if id := os.Getenv("WEZTERM_PANE"); id != "" {
			s.b, s.current = wezterm{command: p.WezTermCommand}, id
		}
	}
	return s
}

func (*source) Name() string { return "pane" }

// Gather returns the words of the other panes that contain the word before
// the cursor, ignoring case.
func (s *source) Gather(ctx context.Context, _ sdk.Host, c *cmp.Context) (cmp.Gathered, error) {
	start := c.KeywordStart()
	g := cmp.Gathered{Start: start}
	typed := strings.ToLower(c.Input[start:])
	if s.b == nil || typed == "" {
		return g, nil
	}
	contents, err := s.contentsOf(ctx)
	if err != nil {
		return g, err
	}
	for _, w := range wordsOf(contents, typed) {
		g.Items = append(g.Items, cmp.Item{Word: w})
	}
	return g, nil
}

// contentsOf returns what was fetched last when it is fresh, and fetches the
// panes otherwise. A fetch goes on when the request is canceled: the next
// request uses it.
func (s *source) contentsOf(ctx context.Context) ([]content, error) {
	s.mu.Lock()
	if s.contents != nil && time.Since(s.at) < s.p.CacheDuration {
		defer s.mu.Unlock()
		return s.contents, nil
	}
	ch := s.loading
	if ch == nil {
		ch = make(chan struct{})
		s.loading = ch
		go s.load(ch)
	}
	s.mu.Unlock()
	select {
	case <-ch:
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.contents, nil
}

func (s *source) load(ch chan struct{}) {
	ctx, cancel := context.WithTimeout(context.Background(), s.p.Timeout)
	defer cancel()
	contents, err := s.fetch(ctx)
	s.mu.Lock()
	if err == nil {
		s.contents, s.at = contents, time.Now()
	}
	s.loading = nil
	s.mu.Unlock()
	close(ch)
}

// fetch takes the text of the panes other than the current one, in
// parallel. A pane whose text cannot be taken is left out.
func (s *source) fetch(ctx context.Context) ([]content, error) {
	panes, err := s.b.panes(ctx)
	if err != nil {
		return nil, err
	}
	var me Pane
	if i := slices.IndexFunc(panes, func(p Pane) bool { return p.ID == s.current }); i >= 0 {
		me = panes[i]
	}
	panes = slices.DeleteFunc(panes, func(p Pane) bool {
		return p.ID == s.current ||
			!*s.p.AllWindows && p.Win != me.Win ||
			!*s.p.AllTabs && p.Tab != me.Tab
	})
	got := make([]*content, len(panes))
	var wg sync.WaitGroup
	for i, p := range panes {
		wg.Go(func() {
			if text, err := s.b.text(ctx, p.ID); err == nil {
				got[i] = &content{pane: p, text: text}
			}
		})
	}
	wg.Wait()
	contents := []content{}
	for _, c := range got {
		if c != nil {
			contents = append(contents, *c)
		}
	}
	return contents, nil
}

var (
	tokenRe = regexp.MustCompile(`[A-Za-z0-9_:/.~-]+`)
	partRe  = regexp.MustCompile(`[A-Za-z0-9]+`)
)

// wordsOf returns the words of the contents that contain typed (in lower
// case), sorted: each token of letters, digits and _:/.~- without the : and
// . at its end, and the runs of letters and digits in it, as cmp-pane does.
func wordsOf(contents []content, typed string) []string {
	seen := map[string]bool{}
	var ws []string
	add := func(w string) {
		if !seen[w] {
			seen[w] = true
			ws = append(ws, w)
		}
	}
	for _, c := range contents {
		for _, t := range tokenRe.FindAllString(c.text, -1) {
			if !strings.Contains(strings.ToLower(t), typed) {
				continue
			}
			cleaned := strings.TrimRight(t, ":.")
			if cleaned == "" {
				continue
			}
			add(cleaned)
			for _, part := range partRe.FindAllString(t, -1) {
				add(part)
			}
		}
	}
	slices.Sort(ws)
	return ws
}

var _ cmp.Source = (*source)(nil)
