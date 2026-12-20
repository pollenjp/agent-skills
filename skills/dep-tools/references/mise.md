# mise で依存ツールを用意する

選択順の 1 番目。`SKILL.md` の「mise で書くときの形」の細部と、CI の形・flake から移す手順。

## mise と nix flake の使い分け

| 用意するもの | 使うもの |
| --- | --- |
| 言語ランタイム (node・python・go など) | mise (`[tools]` の core の道具) |
| npm・pipx・cargo・go の道具、GitHub の release の単体の binary | mise (`npm:`・`pipx:`・`cargo:`・`go:`・`aqua:`・`github:` の backend) |
| 共有ライブラリ・フォント・Chromium のように system の library に依るもの | nix flake (Linux)。Windows は別の手を探す (無ければ選択順の 3) |
| nixpkgs にしか無い道具 | nix flake (Linux) |

- これが推奨の形 (mise + 極小の nix flake。わけは SKILL.md の「推奨の形」)。表の上の 2 行 (ランタイムと単体の道具) を
  flake に置かない
- Windows には Nix が無い。Windows でも流す script は、mise の道具だけで動く形にする
- 1 つの repo で両方を使ってよい。mise の `mise.toml` と flake の `nix/` を並べ、script はそれぞれの道具を
  それぞれの形で起こす。両方が要るコマンドは `nix develop path:./nix --command mise exec -- <cmd>` で起こす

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
- `--locked` で URL と checksum まで固まるのは、URL を lock する backend (core の node・python、`aqua:` など) だけ。
  `cargo:`・`go:` のように source から組む backend は版しか固まらない。GitHub の release の binary があり aqua の registry に
  載っていれば `aqua:` で書き、`mise.lock` に OS ごとの URL と checksum が入ったかを見る (入らない backend もある)
- 手元で `--locked` を試して、global の `~/.config/mise/config.toml` の道具 (repo の lock に無いもの) で落ちるなら、
  `MISE_LOCKED_SCOPES=project` を付ける (lock を求めるのを repo の設定の道具だけにする)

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
  同じ (pjp:dep-release-age)。`package.json` などのプロジェクトの依存の猶予は、mise ではなくそれぞれの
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

## CI

道具は mise で入れ、nix は極小の devShell が要る job だけで使う (SKILL.md の「推奨の形」)。GitHub Actions の例で、`mise.toml` に
node と pnpm を、`nix/` の flake に Chromium とフォント (SKILL.md の「`flake.nix` の骨組み」) を置いた repo の形。action は
commit の SHA で固定し、版をコメントに書く (SHA と版は書いた時点のもの。写すときは、公開から 7 日以上たった版の SHA に替える)。

```yaml
name: ci

on:
  pull_request:
  push:
    branches: [main]

permissions:
  contents: read

jobs:
  # 単体のランタイム・CLI だけで済む job。nix は入れない
  test:
    runs-on: ubuntu-latest
    timeout-minutes: 20
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          persist-credentials: false

      # mise を入れ、mise.toml の道具を入れる。mise.lock があれば --locked を付ける (lock の URL と checksum だけを使う)
      - uses: jdx/mise-action@138657d3802327733c2c415677eb495ff96a46ca # v5.6.0
        with:
          version: 2026.12.6 # mise 自身も全部の桁まで固定する

      - run: mise exec -- pnpm install --frozen-lockfile
      - run: mise exec -- pnpm test

  # Chromium とフォントが要る job。それだけを極小の flake (nix/) の devShell から取る
  e2e:
    runs-on: ubuntu-latest
    timeout-minutes: 30
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          persist-credentials: false

      - uses: DeterminateSystems/nix-installer-action@ef8a148080ab6020fd15196c2084a2eea5ff2d25 # v22

      - uses: jdx/mise-action@138657d3802327733c2c415677eb495ff96a46ca # v5.6.0
        with:
          version: 2026.12.6

      - run: mise exec -- pnpm install --frozen-lockfile
      # node と pnpm は mise から、Chromium とフォントは devShell から (道具の flake は path: で読む)
      - run: nix develop path:./nix --command mise exec -- pnpm run test:e2e
```

- `jdx/mise-action` は `version` を省くと、猶予 (`minimum_release_age`。既定は 24h) を満たす最新の mise を入れる。mise の版を
  固定しないなら、`minimum_release_age: 7d` を渡す
- `mise.lock` に CI の OS の分 (`linux-x64` など) を入れておく (`--locked` は lock に無い道具を落とす)
- 極小の flake の `flake.lock` の番人 (`flake-lock-age check`) は別の job に置く
  (`references/lock-age.md` の「新しいリポジトリへ入れる」)。mise の道具の版は、`mise.lock` と猶予の設定が守る

### mise の無い runner

nix はあるが mise の無い runner (self-hosted の NixOS など) では、極小の flake に mise だけの devShell を足し、job の shell を
そこへ向けて mise を起こす。

```nix
# nix/flake.nix の devShells に足す
mise = pkgs.mkShellNoCC { packages = [ pkgs.mise ]; };
```

```yaml
jobs:
  test:
    runs-on: [self-hosted, linux]
    timeout-minutes: 20
    defaults:
      run:
        shell: nix develop path:./nix#mise --command bash --noprofile --norc -eo pipefail {0}
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          persist-credentials: false

      - run: mise install --locked
        env:
          GITHUB_TOKEN: ${{ github.token }} # mise が GitHub の API を使うときの回数の制限を避ける (mise-action は既定で渡す)

      - run: mise exec -- pnpm install --frozen-lockfile
      - run: mise exec -- pnpm test
```

- nixpkgs の mise は nixpkgs の遅れに乗るが、mise は道具を入れる役だけで、道具の版は `mise.lock` が決める
- NixOS の runner で mise の prebuilt (動的リンクの binary) を動かすには、nix-ld が要る (上の「node を mise で入れる」)
- GitHub の runner と self-hosted の runner の両方で回す job は、`DeterminateSystems/nix-installer-action` の step に
  `if: runner.environment == 'github-hosted'` を付け、どちらでも mise だけの devShell から mise を起こす

## flake から移す

flake の devShell の単体のランタイム・CLI を mise へ移す手順 (移すかどうかは SKILL.md の「既存の flake から mise へ移す」で
決める)。

1. 今の版を見る: `nix develop path:./nix --command node --version` (道具ごとに)。本番の Dockerfile があれば、その image の版も見る
2. その版を全部の桁まで `mise.toml` の `[tools]` に書き、`mise lock --platform …` で `mise.lock` を作る (上の「`mise.lock`」)。
   版はここで変えない。Dockerfile と揃えるなど版を変えるのは別の commit にする (移したことで壊れたのか、版を変えて壊れたのかを
   分けて確かめるため)
3. flake の devShell の `packages` から外す。`flake.lock` は上げない (外しただけなら、残る道具の版は変わらない)
4. 道具を起こす側を直す: script の入り直しは `nix develop` から `mise exec` へ (上の「script から道具を起こす」)、CI は上の
   「CI」の形へ。`.envrc` (`use flake`)・README・AGENTS.md の手順も直す
5. devShell に何も残らなければ、flake ごと消す (`flake.nix`・`flake.lock`・`release-age.nix`・`vulnxscan-whitelist.csv`、CI の
   lock-age の並び、`.envrc` の `use flake`)
6. devShell に入っていない shell で `mise exec -- <cmd>` が動くかを確かめ、CI を流す
