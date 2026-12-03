package pane

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Shougo/goda-cmp.vim/cmp"
)

// fakeKitty answers the remote control commands ls and get-text on a unix
// socket, as kitty does, with the windows of texts: window id -> text, all
// in tab 2 of OS window 1 but window 9, in tab 3 of OS window 4. It counts
// the commands of ls.
func fakeKitty(t *testing.T, texts map[int]string) (listen string, lists *atomic.Int32) {
	t.Helper()
	// A short path: the path of a unix socket is limited to about 100 bytes.
	dir, err := os.MkdirTemp("", "kp")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "s")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	lists = &atomic.Int32{}
	answer := func(conn net.Conn) {
		defer conn.Close()
		buf, err := bufio.NewReader(conn).ReadBytes('\\')
		if err != nil {
			return
		}
		var req struct {
			Cmd     string `json:"cmd"`
			Payload struct {
				Match string `json:"match"`
			} `json:"payload"`
		}
		body := bytes.TrimSuffix(bytes.TrimPrefix(buf, []byte(kittyPrefix)), []byte(kittySuffix))
		if err := json.Unmarshal(body, &req); err != nil {
			return
		}
		res := kittyResponse{OK: true}
		switch req.Cmd {
		case "ls":
			lists.Add(1)
			type win struct {
				ID int `json:"id"`
			}
			type tab struct {
				ID      int   `json:"id"`
				Windows []win `json:"windows"`
			}
			type osw struct {
				ID   int   `json:"id"`
				Tabs []tab `json:"tabs"`
			}
			o1 := osw{ID: 1, Tabs: []tab{{ID: 2}}}
			o4 := osw{ID: 4, Tabs: []tab{{ID: 3}}}
			for id := range texts {
				if id == 9 {
					o4.Tabs[0].Windows = append(o4.Tabs[0].Windows, win{id})
				} else {
					o1.Tabs[0].Windows = append(o1.Tabs[0].Windows, win{id})
				}
			}
			b, _ := json.Marshal([]osw{o1, o4})
			res.Data = string(b)
		case "get-text":
			var id int
			if _, err := fmtSscan(req.Payload.Match, &id); err != nil {
				res = kittyResponse{Error: "no match"}
			} else if text, ok := texts[id]; ok {
				res.Data = text
			} else {
				res = kittyResponse{Error: "no window"}
			}
		}
		b, _ := json.Marshal(res)
		conn.Write([]byte(kittyPrefix + string(b) + kittySuffix))
	}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go answer(conn)
		}
	}()
	return "unix:" + path, lists
}

func fmtSscan(match string, id *int) (int, error) {
	var n int
	for _, r := range match[len("id:"):] {
		if r < '0' || r > '9' {
			return 0, errors.New("not a number")
		}
		n = n*10 + int(r-'0')
	}
	*id = n
	return 1, nil
}

func gather(t *testing.T, s cmp.Source, input string) []string {
	t.Helper()
	g, err := s.Gather(context.Background(), nil, &cmp.Context{Input: input})
	if err != nil {
		t.Fatal(err)
	}
	var ws []string
	for _, it := range g.Items {
		ws = append(ws, it.Word)
	}
	return ws
}

func TestKitty(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix sockets")
	}
	listen, lists := fakeKitty(t, map[int]string{
		1: "the current window: ignored-word",
		2: "$ cd ~/src/goda-cmp\nbuilding goda-cmp.vim...",
		9: "another-window says GODA",
	})
	t.Setenv("KITTY_WINDOW_ID", "1")
	t.Setenv("KITTY_LISTEN_ON", listen)
	t.Setenv("WEZTERM_PANE", "")
	s := New(Params{})
	want := []string{"GODA", "cmp", "goda", "goda-cmp.vim", "src", "vim", "~/src/goda-cmp"}
	if got := gather(t, s, "see go"); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := gather(t, s, "ignored"); len(got) != 0 {
		t.Errorf("the current window: got %q", got)
	}
	// What was fetched is used for a while.
	if n := lists.Load(); n != 1 {
		t.Errorf("ls %d times", n)
	}
	// The other OS windows and tabs can be left out.
	s = New(Params{AllWindows: new(false)})
	if got := gather(t, s, "goda"); slices.Contains(got, "GODA") || !slices.Contains(got, "goda") {
		t.Errorf("AllWindows false: got %q", got)
	}
	s = New(Params{AllTabs: new(false)})
	if got := gather(t, s, "goda"); slices.Contains(got, "GODA") {
		t.Errorf("AllTabs false: got %q", got)
	}
}

func TestKittyRefresh(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix sockets")
	}
	listen, lists := fakeKitty(t, map[int]string{1: "", 2: "word"})
	t.Setenv("KITTY_WINDOW_ID", "1")
	t.Setenv("KITTY_LISTEN_ON", listen)
	s := New(Params{CacheDuration: time.Millisecond})
	gather(t, s, "wo")
	time.Sleep(5 * time.Millisecond)
	gather(t, s, "wo")
	if n := lists.Load(); n != 2 {
		t.Errorf("ls %d times", n)
	}
}

func TestNoTerminal(t *testing.T) {
	t.Setenv("KITTY_WINDOW_ID", "")
	t.Setenv("WEZTERM_PANE", "")
	if got := gather(t, New(Params{}), "word"); len(got) != 0 {
		t.Errorf("got %q", got)
	}
	// kitty without a socket.
	t.Setenv("KITTY_WINDOW_ID", "1")
	t.Setenv("KITTY_LISTEN_ON", "")
	if got := gather(t, New(Params{}), "word"); len(got) != 0 {
		t.Errorf("got %q", got)
	}
}

func TestNewKitty(t *testing.T) {
	for in, want := range map[string]*kitty{
		"unix:/tmp/kitty-1":   {"unix", "/tmp/kitty-1"},
		"unix:@kitty":         {"unix", "@kitty"},
		"tcp:localhost:12345": {"tcp", "localhost:12345"},
		"":                    nil,
		"fd:3":                nil,
		"unix:":               nil,
	} {
		got, ok := newKitty(in)
		if want == nil {
			if ok {
				t.Errorf("%q: got %+v", in, got)
			}
			continue
		}
		if !ok || *got != *want {
			t.Errorf("%q: got %+v, want %+v", in, got, want)
		}
	}
}

func TestWezTerm(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	dir := t.TempDir()
	command := filepath.Join(dir, "wezterm")
	script := `#!/bin/sh
case "$2" in
list) echo '[{"window_id":0,"tab_id":0,"pane_id":0},{"window_id":0,"tab_id":1,"pane_id":5}]' ;;
get-text) [ "$4" = 5 ] && echo 'make wezterm-target' ;;
esac
`
	if err := os.WriteFile(command, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KITTY_WINDOW_ID", "")
	t.Setenv("WEZTERM_PANE", "0")
	s := New(Params{WezTermCommand: command})
	if got, want := gather(t, s, "targ"), []string{"target", "wezterm", "wezterm-target"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCanceled(t *testing.T) {
	s := &source{p: Params{CacheDuration: time.Second}, b: blocked{}, loading: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Gather(ctx, nil, &cmp.Context{Input: "word"}); err == nil {
		t.Error("want an error")
	}
}

type blocked struct{}

func (blocked) panes(ctx context.Context) ([]Pane, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func (blocked) text(ctx context.Context, _ string) (string, error) {
	<-ctx.Done()
	return "", ctx.Err()
}

func TestWordsOf(t *testing.T) {
	cs := []content{{text: "Error: see ./path/to.go:12: and https://example.com/x."}}
	want := []string{"./path/to.go:12", "12", "go", "path", "to"}
	if got := wordsOf(cs, "to.go"); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	// Case is ignored; the : at the end is dropped.
	if got := wordsOf(cs, "error"); !slices.Equal(got, []string{"Error"}) {
		t.Errorf("got %q", got)
	}
}
