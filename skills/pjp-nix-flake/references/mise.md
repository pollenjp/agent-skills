# mise で依存ツールを用意する

選択順の 1 番目。`SKILL.md` の「mise で書くときの形」の細部。

## mise と nix flake の使い分け

| 用意するもの | 使うもの |
| --- | --- |
| 言語ランタイム (node・python・go など) | mise (`[tools]` の core の道具) |
| npm・pipx・cargo・go の道具、GitHub の release の単体の binary | mise (`npm:`・`pipx:`・`cargo:`・`go:`・`aqua:`・`github:` の backend) |
| 共有ライブラリ・フォント・Chromium のように system の library に依るもの | nix flake (Linux)。Windows は別の手を探す (無ければ選択順の 3) |
| nixpkgs にしか無い道具 | nix flake (Linux) |

- Windows には Nix が無い。Windows でも流す script は、mise の道具だけで動く形にする
- 1 つの repo で両方を使ってよい。mise の `mise.toml` と flake の `nix/` を並べ、script はそれぞれの道具を
  それぞれの形で起こす

## `mise.toml`

```toml
[tools]
node = "24.11.1"
python = "3.13.9"
"npm:prettier" = "3.6.2"
"aqua:cli/cli" = "2.83.0"

[settings]
lockfile = true
minimum_release_age = "7d"
```

- **版は全部の桁まで書く。** `"24"`・`"lts"`・`"latest"` は入れるたびに解き直され、マシンごとに違う版が入る。
  `mise.lock` が版を固定するが、`mise.toml` を読んだ人にも版が分かるように書く
- 置き場所は repo の root か、script のディレクトリ (その script だけの道具なら)。mise は今のディレクトリから
  上へ `mise.toml` を探して重ねる
- `[tasks]` に手順を書いてもよいが、Claude などのエージェントや CI からも呼ぶ script は `scripts/` に置き、
  道具は下の「script から道具を起こす」の形で起こす

## `mise.lock`

- `lockfile = true` で、`mise install`・`mise lock` が `mise.toml` の隣に `mise.lock` を書く (道具ごとに版・
  checksum・取りに行く URL)。`mise.toml` と一緒に commit する
- 使う OS の分を入れておく: `mise lock --platform linux-x64,linux-arm64,macos-arm64,windows-x64`
  (`lockfile_platforms` の設定でも決められる)。入っていない OS で入れると、その場で解いて足す
- CI は `mise install --locked` (か `MISE_LOCKED=1`) で、lock にある URL だけを使い、lock に無いものは落とす

## 版を上げる (猶予)

```sh
mise upgrade --bump node --dry-run   # 上げ先を見る
mise upgrade --bump node             # mise.toml の版と mise.lock を書き直す
```

- `minimum_release_age` が、版を解くとき (`--bump`・`latest`・`"24"` のような書き方) に、公開から猶予の日数より
  新しい版を外す。その場だけ変えるなら `mise upgrade --minimum-release-age 7d`
- 全部の桁まで書いた版は、猶予より新しくてもそのまま入る。手で版を書き換えるときは公開日を自分で確かめる
  (`mise ls-remote <tool>`・その道具の release の日付)
- 公開日を持たない backend では猶予が効かないことがある。上げた版の公開日を見て確かめる
- 猶予の日数とわけ (7 日)・緊急の CVE で猶予を外すときにユーザーに確かめることは、npm や uv のプロジェクトの依存と
  同じ (pjp-dep-release-age)。`package.json` などのプロジェクトの依存の猶予は、mise ではなくそれぞれの
  パッケージマネージャで設定する

## trust

- `[settings]`・`[env]`・template を書いた `mise.toml` は、trust されるまで mise が読まない
  (`[settings]` の `minimum_release_age` も効かない)。素の `[tools]` だけのファイルは trust が要らない
- `mise exec`・`mise install`・`mise run` は、paranoid モードでなければ、効いているファイルを自動で trust する。
  古い mise・paranoid モードでは `mise trust <mise.toml>` を 1 回打つ (`mise trust --show` で見る)
- repo の main の checkout で trust すると、その repo の git worktree の同じパスも trust される (paranoid では
  されない)
- 他人の repo の `mise.toml` を trust する前に中身を読む (`[env]` の `_.source` などで任意のコマンドが流れる)

## script から道具を起こす

shell の activate (`mise activate`) や shim の PATH を前提にせず、`mise exec` で起こす。script のディレクトリを
`-C` で渡すと、どこから呼んでも同じ `mise.toml` を読む。

```bash
#!/usr/bin/env bash
set -eu -o pipefail

if ! command -v node &>/dev/null; then
  if [[ -z ${MY_SCRIPT_MISE_REEXEC:-} ]] && command -v mise &>/dev/null; then
    export MY_SCRIPT_MISE_REEXEC=1
    script_dir=$(cd -- "$(dirname -- "$(readlink -f -- "$0")")" && pwd -P)
    exec mise exec -C "${script_dir}" -- "$0" "$@"
  fi
  echo "node が見つかりません。mise があれば mise.toml の道具で入り直します。" >&2
  exit 1
fi
```

- 印を付けて 1 回だけにする (入り直しても道具が揃わないときの無限ループ防止)。`readlink -f` は
  symlink 越しに呼ばれたときに、実体のディレクトリの `mise.toml` を読むため
- `mise exec` は無い道具を先に入れる (`exec_auto_install` が on のとき。既定は on)
- PowerShell の script も同じく `mise exec -C <dir> -- <cmd>` で起こす。Windows では `mise.exe` を呼ぶ

## node を mise で入れる

- mise の core の node は nodejs.org の公式の配布物を入れ、`SHASUMS256.txt` で確かめる (`node.verify`。既定は on)。
  `mise.lock` に checksum が入り、猶予も効く
- nix の devShell の node (nixpkgs が組んだもの) と比べて、版の選べる幅は広く (patch の版まで選べる)、
  Linux・macOS・Windows で同じ版を入れられる
- **NixOS では、公式の配布物 (動的リンクの binary) は nix-ld などが無いと動かない。** mise の node・python の
  prebuilt を NixOS で使うなら、そのホストに nix-ld を入れる。入れられないホストだけで使う script は flake で
  用意する
- npm の道具 (`npm:<pkg>`) は、その node で入る。`npm install -g` の代わりに `[tools]` に書く
