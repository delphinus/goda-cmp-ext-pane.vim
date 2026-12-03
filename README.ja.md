# goda-cmp-ext-pane.vim

[English](README.md)

> [!NOTE]
> goda-cmp.vim 自体が開発の途中のため、それに合わせてこのプラグインの API も変わることがあります。

[goda-cmp.vim](https://github.com/Shougo/goda-cmp.vim) 用のソース。端末 ([kitty](https://sw.kovidgoyal.net/kitty/) か [WezTerm](https://wezterm.org/)) のほかのペイン (ウィンドウ) に出ている語を補完する。[cmp-pane](https://github.com/delphinus/cmp-pane) と同じことをする。

- kitty には、リモート制御のソケット (`$KITTY_LISTEN_ON`) でウィンドウの一覧と、それぞれの表示内容を聞く。プロセスは起動しない。WezTerm には `wezterm cli` で聞く。
- 候補は、カーソルの前の語を含む語 (大文字と小文字は区別しない)。英字・数字・`_:/.~-` の並び (末尾の `:` と `.` は除く) と、その中の英字と数字の並び。
- ソースは 1 文字ごとに聞き直されるので、取った内容は `CacheDuration` のあいだ使い回す。
- どれも goda-cmp のプロセスの中で動くので、エディタは止まらない。Lua で書いたソースがペインごとにコマンドを起動すると、macOS では、そのたびに Neovim のメインループが数ミリ秒止まる。

## インストール

プラグインマネージャで goda-cmp.vim と一緒に入れる。`g:goda#workspace` があれば (goda-pm.vim が設定する)、`goda#build()` は入れたプラグインで設定をビルドする。そうでなければ、設定の Go のモジュールに足す:

```sh
go get github.com/delphinus/goda-cmp-ext-pane.vim
```

kitty では、`kitty.conf` でソケットからのリモート制御を許可しておく:

```
allow_remote_control yes
listen_on unix:/tmp/kitty-{kitty_pid}
```

パスワード (`remote_control_password`) には対応していない。

## 設定

設定の `main.go` で:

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

端末はエディタの環境変数で見分ける。kitty なら `$KITTY_WINDOW_ID` と `$KITTY_LISTEN_ON`、WezTerm なら `$WEZTERM_PANE`。どちらも無ければ、ソースは何も出さない。

### Params

| フィールド | 既定値 | 説明 |
|---|---|---|
| `AllTabs` | `true` | ほかのタブのペインも取る。 |
| `AllWindows` | `true` | ほかの OS のウィンドウのペインも取る。 |
| `CacheDuration` | 2 秒 | 取った内容を使い回す時間。 |
| `Timeout` | 3 秒 | ペインを 1 回取るときの上限。 |
| `WezTermCommand` | `"wezterm"` | WezTerm のコマンド。 |

## ライセンス

MIT。LICENSE を参照。
