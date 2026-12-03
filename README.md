# goda-cmp-ext-pane.vim

[日本語](README.ja.md)

> [!NOTE]
> goda-cmp.vim itself is under active development, so the API of this plugin
> may change to follow it.

A source for [goda-cmp.vim](https://github.com/Shougo/goda-cmp.vim) that
completes the words shown in the other panes (windows) of the terminal:
[kitty](https://sw.kovidgoyal.net/kitty/) or
[WezTerm](https://wezterm.org/). It does what
[cmp-pane](https://github.com/delphinus/cmp-pane) does.

- kitty is asked through its remote control socket (`$KITTY_LISTEN_ON`) for
  the list of the windows and the text of each one, with no process started.
  WezTerm is asked with `wezterm cli`.
- The candidates are the words that contain the word before the cursor,
  ignoring case: each run of letters, digits and `_:/.~-` (without `:` and
  `.` at its end), and the runs of letters and digits in it.
- What is fetched is used for `CacheDuration`, as a source is asked again on
  each keystroke.
- Everything runs in the process of goda-cmp, so nothing stops the editor. A
  source written in Lua that runs a command for each pane stops the main loop
  of Neovim for a few milliseconds each time on macOS.

## Installation

Install it with your plugin manager next to goda-cmp.vim. With
`g:goda#workspace` (goda-pm.vim sets it), `goda#build()` builds your
configuration with the installed plugin. Otherwise, add it to the Go module of
your configuration:

```sh
go get github.com/delphinus/goda-cmp-ext-pane.vim
```

For kitty, the remote control must be allowed on a socket, in `kitty.conf`:

```
allow_remote_control yes
listen_on unix:/tmp/kitty-{kitty_pid}
```

A password (`remote_control_password`) is not supported.

## Configuration

In the `main.go` of your configuration:

```go
import (
	"github.com/Shougo/goda-cmp.vim/cmp"

	"github.com/delphinus/goda-cmp-ext-pane.vim/ext/source/pane"
)

func main() {
	b := cmp.New()
	// ...
	b.AddSource(pane.New(pane.Params{}))
	b.PatchGlobal(cmp.Config{
		Sources: []string{"around", "buffer", "pane"},
		SourceOptions: map[string]cmp.SourceOption{
			"pane": {MinAutoCompleteLength: new(2)},
		},
	})
	b.Main()
}
```

The terminal is found by the environment of the editor: `$KITTY_WINDOW_ID`
and `$KITTY_LISTEN_ON` for kitty, `$WEZTERM_PANE` for WezTerm. Without them,
the source gives nothing.

### Params

| Field | Default | Description |
|---|---|---|
| `AllTabs` | `true` | Takes the panes of the other tabs too. |
| `AllWindows` | `true` | Takes the panes of the other OS windows too. |
| `CacheDuration` | two seconds | How long what is fetched is used. |
| `Timeout` | three seconds | Bounds a fetch of the panes. |
| `WezTermCommand` | `"wezterm"` | The command of WezTerm. |

## License

MIT, see LICENSE.
