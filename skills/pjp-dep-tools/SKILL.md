---
name: pjp-dep-tools
description: >-
  repo や script が手元に無い外部ツールを要求するとき、その依存を mise・nix flake・system の
  どれで用意するかを選び、書くときに読む (旧名 pjp-nix-flake)。script を足してそれが未インストールの
  コマンド (node・python・go・pnpm・npm や pipx の道具など) を使うとき、「依存ツールを入れて」
  「この repo に mise.toml を用意して」「nix flake を用意して」「devShell を作って」と言われたとき、
  `pip install` / `npm install -g` / `apt install` / `brew install` を打ちたくなったとき、
  Windows でも動く用意の仕方を選ぶとき、CI で道具を入れる形を決めるとき、flake に入れたランタイム・CLI の
  CVE の直しを nixpkgs を待たずに入れたいとき・mise へ移すかを決めるときに使う。推奨は mise + 極小の
  nix flake の役割分離で、単体のランタイム・CLI は mise (`mise.toml` に全部の桁まで固定し、`mise.lock` と
  minimum_release_age の猶予を効かせる)、nix flake は mise で用意できないもの (共有ライブラリ・フォント・
  Chromium のように system の library に依るもの・nixpkgs にしか無い道具) だけにする。mise の書き方
  (lock・trust・CI・script から起こす形)、flake の作法 (flake だけのディレクトリを `path:` で読む置き場所・
  骨組み・devShell へ入り直す script・`flake.lock` を commit する理由)、`nix flake update` で `flake.lock` を
  上げるときの 7 日の遅延と期間付きの例外 (`release-age.nix`。CI の lock-age が落ちるときも)、
  `nix develop`・nix-direnv で /nix/store に repo の写しがたまるとき (lazy-trees・Nix 2.35)、`.env` の
  読み込みなどのハマりどころを含む。
---

# pjp-dep-tools (依存ツールの用意: mise → nix flake → system)

script や repo が、手元に無い外部ツールを要求するときの用意の仕方。既定は mise で、nix flake は
mise で用意できないものを Linux で用意するときに使う。推奨の形は、単体のランタイム・CLI を mise に、
nix flake を mise で用意できないものだけに分ける「mise + 極小の nix flake」(下の「推奨の形」)。

## 選択順

1. **mise** — `mise.toml` の `[tools]` に全部の桁まで固定して書く（Linux も Windows も。node・python・go・
   npm や pipx・aqua の道具など、mise で入るものはこれ）。`mise.lock` と minimum_release_age の猶予が効く
   （下の「mise で書くときの形」）
2. **nix flake** — mise で用意できないもの（共有ライブラリ・フォント・Chromium のように system の library に
   依るもの・nixpkgs にしか無い道具）を Linux で用意するとき。Windows では使えない。その skill / repo に
   `flake.nix` と `flake.lock` を置き（repo では flake だけのディレクトリ。下の「flake を置く場所」）、
   devShell に入れる
3. **system へ直接入れる** — 1 も 2 も不可能なときだけ

**`pip install` / `npm install -g` / `sudo apt install` / `brew install` は実行しない。**
3 を選ぶ場合は、1 と 2 が不可能な理由を述べて**確認を取ってから**にする。

- 1 つの repo で両方を使ってよい（node は mise、Chromium とフォントは flake など。下の「推奨の形」）。
  Windows でも動かす script は、mise の道具だけで動く形にする
- 前に flake で用意した repo・skill（node や uv を devShell に入れている）は、下の「既存の flake から mise へ移す」で
  移すかを決める

ここで決めているのは **その script / repo に閉じた依存**。自分のグローバル環境に
何を入れるか（グローバル CLI・言語ランタイム）は別の話で、この skill は決めない（その環境の決まりに従う）。

## 推奨の形

単体のランタイム・CLI は mise に置き、nix flake には mise で用意できないものだけを置く。flake の devShell に
node・pnpm・uv・linter などを並べない。

| 置き場所 | 置くもの | 例 |
| --- | --- | --- |
| mise (`mise.toml` + `mise.lock`) | 単体のランタイム・CLI | node・pnpm・python・uv・go、npm や pipx の道具、GitHub の release の binary (cargo-audit・linter など) |
| nix flake (`nix/flake.nix` + `flake.lock`) | system の library に依るもの・nixpkgs にしか無い道具 | Chromium・フォント・C のツールチェーン (cc・cmake・pkg-config)・共有ライブラリ |

わけ:

- **CVE の直しを、入れると決めたその日に入れられる（nixpkgs と Hydra を待たない）。** flake の道具は、上流の直しが
  nixpkgs に入り、Hydra が組んで channel が進むのを待ち、さらに猶予の 7 日（下の「新しすぎる revision を pin しない」）を
  待つ。猶予の例外（`release-age.nix`）を書いても、nixpkgs の channel にまだ無い直しは入らない。mise は上流の release を
  直に取る。ふだんは公開から 7 日たってから `mise upgrade --bump <tool>` で上げ、急ぐときは直した版を全部の桁まで書けば
  猶予に止められずに入る（猶予を外すのはユーザーに確かめてから。pjp-dep-release-age）
- **1 つ上げるのに全体を巻き込まない。** flake の道具は `flake.lock` の nixpkgs の 1 点の pin で決まるので、CLI を 1 つ
  上げたいだけでも、Chromium やツールチェーンを含む閉包が全部動く（猶予の例外も nixpkgs ごと新しくする）。mise は道具ごとに
  版を持ち、上げた道具だけが変わる
- **Dockerfile と版を揃えられる。** 本番のコンテナを公式の image の版（`node:24.11.1-…` など）で組んでいても、nixpkgs が
  出せるのは pin した revision にある版だけ。mise は patch の版まで選べるので、開発と CI を本番と同じ版にできる

形:

- flake は極小に保つ。道具の flake は `nix/` に置き（下の「flake を置く場所」）、devShell には mise で用意できないものだけを
  並べる（下の「`flake.nix` の骨組み」）。flake に置くものが無くなったら、flake ごと消す
- CI は mise で道具を入れ、nix は極小の devShell が要る job だけで使う。mise の無い runner（self-hosted の NixOS など）では、
  極小の flake の mise だけの devShell から mise を起こす → `references/mise.md` の「CI」

## 既存の flake から mise へ移す

flake の devShell に単体のランタイム・CLI を並べている repo・skill は、mise へ移す（上の「推奨の形」）。

| flake の中のもの | どうするか |
| --- | --- |
| 単体のランタイム・CLI を devShell の `packages` に並べただけ | mise へ移す |
| nix の derivation の材料（`importNpmLock`・`buildNpmPackage` で組む、`makeWrapper` で包む、`${pkgs.nodejs}` を書いている） | 残す（移すと、組み立てを nix の外で書き直すことになる） |
| mise で用意できないもの | 残す（極小の flake の役） |

- **いつ移すか:** その道具に CVE が出た・Dockerfile と版がずれた・その道具だけを上げたいのに nixpkgs ごと動く、のどれかに
  当たったら、その PR で移す。当たらなくても、次にその flake か道具を触る PR（版を上げる・道具を足す・CI を作る）で移す
- **残してよいとき:** Nix だけを要るものとして配っている script（使う人に mise を求めていない skill など）が、Chromium や
  フォントのためにどのみち devShell に入るとき（移すと、使う人に mise も求めることになる）。その道具に CVE が出たら、
  移すかを考え直す
- 移し方（版を変えずに移す・script と CI の直し・flake が空になったとき）→ `references/mise.md` の「flake から移す」

## mise で書くときの形

```toml
# mise.toml (repo の root か、script のディレクトリ)
[tools]
node = "24.11.1"            # 全部の桁まで書く ("24"・"lts"・"latest" にしない)
python = "3.13.9"
"npm:prettier" = "3.6.2"    # npm の道具
"aqua:cli/cli" = "2.83.0"   # aqua の registry にある道具

[settings]
lockfile = true                 # mise.lock を書く
minimum_release_age = "7d"      # 出たばかりの版を選ばない (版を上げるとき)
```

```sh
mise lock                    # mise.lock を作る・書き直す (版・checksum・URL。使う OS は --platform で足す)
mise install                 # 入れる (CI は --locked で lock の URL だけを使う)
mise exec -- node --version  # 道具を PATH に置いて 1 コマンド流す
mise upgrade --bump node     # 版を上げる (mise.toml と mise.lock を書き直す)
```

- `mise.toml` と `mise.lock` を commit する
- script は `mise exec -C <mise.toml のディレクトリ> -- <cmd>` で道具を起こす（shell の activate を前提にしない）
- `[settings]`・`[env]` を書いた `mise.toml` は trust されるまで読まれない（猶予も効かない）。`mise exec`・`mise install` は
  （paranoid でなければ）自動で trust する。素の `[tools]` だけなら trust は要らない
- node は mise の core の node（nodejs.org の公式の配布物）で、本番の image や前に flake で入れていた node と同じ版を
  入れられる
- 詳しい形（script の雛形・trust・版の上げ方・CI・flake から移す・Windows）→ `references/mise.md`

## nix flake の使い方

ここから下は 2 番目の nix flake の作法。

道具の flake は `flake.nix` と `flake.lock` だけのディレクトリ（例: repo の `nix/`）に置き、
`path:` で読む（下の「flake を置く場所」）。

```sh
nix develop path:./nix                    # devShell に入る (repo の root で)
nix develop path:./nix --command <cmd>    # 1 コマンドだけ実行する
```

版を上げるときは素の `nix flake update` を使わない（下の「新しすぎる revision を
pin しない」）。

```sh
nix run 'github:pollenjp/dotfiles?dir=nix#flake-lock-age' -- update nix
```

## flake を置く場所

**git の repo の中の flake を素のパス（`nix develop`・`nix develop ./nix`・`nix develop "${repo_root}"`）で
読むと、upstream の Nix 2.34 まで（NixOS 26.05 の既定）と lazy-trees を切った Determinate Nix は、repo 全体を
`/nix/store` へ写してから評価する。** 写すのは git で追っているファイル（commit していない変更も）で、作業ツリーが
変わるたびに別の写しになる。テストや script を流し直すうちに repo の写しがたまり、大きい repo ではディスクが一杯になる。

Determinate Nix の lazy-trees（Determinate の既定）と upstream の Nix 2.35 以降は、評価の前に写さず、derivation が
参照した分だけを写す。source を参照しない道具だけの devShell なら、素のパスで読んでも写らない。ただし derivation に
`self` を入れる・`nix flake archive` を打つ（nix-direnv の `use flake` は devShell を作り直すたびに打ち、最新の写しを
GC root にする）と、どの nix でも repo 全体が写る。

道具だけの devShell は、どの nix でも、`flake.nix` と `flake.lock` だけのディレクトリ（例: `<repo>/nix/`）に置き、
`path:` と絶対パスで読む（script からは下の「script から devShell へ入り直す」。direnv なら `use flake path:./nix`）。
写るのはそのディレクトリだけで、中身が同じなら写しは増えない。

**素のパスで読んでいる repo は、今のホストで写らなくても（lazy-trees・Nix 2.35）この形へ直す。** 同じ repo を
Nix 2.34 までのホスト（NixOS 26.05 など）や nix-direnv で読むと写り、devShell に `self` を足した時点でどのホストでも写る。

- **`path:` は git を見ずに、指したディレクトリの中身を全部写す**（追跡していないファイルも、`.gitignore` で
  外したものも。lazy-trees でも `nix flake archive` などで写る）。flake のディレクトリには `flake.nix`・
  `flake.lock`（と `release-age.nix`・`vulnxscan-whitelist.csv`）のほかを置かない。書き出しや `.env` を置くと、
  それも写る（`/nix/store` は誰でも読める）。repo の root やコードのディレクトリを `path:` で指さない
  （`.git`・`node_modules/`・書き出しまで写る）
- `path:` で読むディレクトリは `git add` しなくても読める（git を見ない）。`flake.lock` は commit する
- repo の source を入力にする flake（`src = ./.;` で package を組むもの）は repo を読むのが仕事なので、
  root に置いてよい（写しは避けられない）。道具だけの devShell は、そういう flake に同居させずに分ける
- root に置いた道具だけの flake は、`flake.nix` と `flake.lock` を `git mv` で `nix/` へ動かし、読む側（script の
  `nix develop`・`.envrc` の `use flake`・CI）を `path:` で `nix/` を読む形に変える。`flake.nix` が repo のファイル
  （`./scripts/…` など）を読んでいたら、`path:` では `nix/` の外が見えないので、道具だけの部分を分けてから動かす
- skill の flake（skill のディレクトリに `flake.nix` を置く形）は、skill のディレクトリを `path:` で読む
  （この skill を配る [pollenjp/agent-skills](https://github.com/pollenjp/agent-skills) の `CONTRIBUTING.md` の
  「skill に flake を持たせる」）
- nix の版・lazy-trees ごとに写るもの・写らないものの表、ホストでの確かめ方、素のパスで読んでたまった
  写しの片付け方は `references/gotchas.md`

## `flake.nix` の骨組み

極小の flake は、mise で用意できないものだけを持つ（上の「推奨の形」）。下は Chromium と日本語のフォントだけを持つ形で、
node・pnpm などは `mise.toml` に書く。

`systems` は使う環境に合わせる。**`x86_64-darwin` は nixpkgs 26.11 でサポートが
切れている**ので含めない。nixpkgs の Chromium は Linux だけなので、下の例は Linux だけを並べている（macOS も並べるなら、
Linux だけのものを `lib.optionals pkgs.stdenv.hostPlatform.isLinux [ … ]` で分ける）。

```nix
{
  description = "<repo> の、mise で用意できない道具 (Chromium・フォント)";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
  };

  outputs =
    { nixpkgs, ... }:
    let
      inherit (nixpkgs) lib;

      # nixpkgs の Chromium は Linux だけ
      systems = [
        "x86_64-linux"
        "aarch64-linux"
      ];
      forAllSystems = lib.genAttrs systems;
    in
    {
      formatter = forAllSystems (system: nixpkgs.legacyPackages.${system}.nixfmt);

      devShells = forAllSystems (
        system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
        in
        {
          # node・pnpm などの単体のランタイム・CLI は mise.toml に書き、ここに入れない
          default = pkgs.mkShellNoCC {
            packages = [
              pkgs.chromium # system の library (GTK・NSS など) に依る
            ];
            # store のフォントを fontconfig に足す (ホストのフォントは残る)。無いと日本語が豆腐 (□) になる
            FONTCONFIG_FILE = pkgs.makeFontsConf {
              fontDirectories = [ pkgs.noto-fonts-cjk-sans ];
            };
          };
        }
      );
    };
}
```

- C のツールチェーンが要るなら、その devShell だけを `pkgs.mkShell`（cc 入り）にし、`pkgs.cmake`・`pkgs.pkg-config` などを
  `packages` に足す。要る道具の違う job が並ぶなら、devShell を分けて `nix develop path:./nix#<名前>` で選ぶ
- mise の無い runner のための mise だけの devShell → `references/mise.md` の「CI」

## 新しすぎる revision を pin しない

**上げ先は追跡先の先端ではなく、公開から 7 日以上経った revision に限る。**
出たばかりのものを掴まないための遅延で、npm / pnpm の `minimumReleaseAge` に相当する
（パッケージマネージャ側で同じ 7 日を適用する話は pjp-dep-release-age skill）。
`flake.nix` を持つリポジトリは全部これに従う。道具 `flake-lock-age` は公開の
[pollenjp/dotfiles](https://github.com/pollenjp/dotfiles) が flake の app として配っているので、`nix run` で呼ぶ。

```sh
FLA="github:pollenjp/dotfiles?dir=nix#flake-lock-age"

nix run "${FLA}" -- resolve   # 選ばれる revision を見るだけ
nix run "${FLA}" -- update    # その revision へ更新し、入る閉包をスキャン
nix run "${FLA}" -- check     # 今の flake.lock を検査 (CI 用)
```

対象は今のディレクトリの flake。ほかの場所の flake はディレクトリを渡す（`-- update nix`。
複数並べてもよい）。`update` は `flake.nix` と `flake.lock` だけを一時ディレクトリへ写して
`nix flake update` し、`flake.lock` を戻すので、git の repo の中の flake でも repo は写らない
（相対パスの input（`path:./x` など）を持つ flake だけは、その場で update する）。

`update` は lock を書いたあと、その lock で実際に入る閉包のスキャン
（`closure-scan`、OSV / GHSA / NVD 照合）を自動で差し込む。whitelist
（`<flake>/vulnxscan-whitelist.csv`）が無いうちは表示だけで落ちないが、
**表に目を通してからツールを実行する**こと（そのための差し込み。初回の lock で
特に効く）。`--no-scan` で飛ばせる。理由と whitelist の作り方は
`references/lock-age.md`。スキャンは flake を評価するので、flake だけのディレクトリ
（下にディレクトリを持たない）は `path:` で読む（ほかは素のパスで読み、git の repo の中なら
Nix 2.34 までの nix などで repo が写る）。

スキャナ（sbomnix）は、その flake の pin から組む。pin で組めなければ（nixpkgs で
sbomnix の依存が壊れた時期）、`flake-lock-age` を配る dotfiles の pin、その flake の `flake.lock` の git の
履歴にある前の pin の順に退いて照らし、警告を出す（どれも遅延を守った pin。findings
の判定は変わらない）。前の pin の sbomnix を PATH に置く回り道は要らない。

対象は root の直下 input **すべて**。1 つでも先端に張り付いていれば意味がない。
input ごとに測り方が変わる（nixpkgs はチャンネル公開時刻、その他の GitHub input は
commit 時刻）が、それは script 側が `flake.lock` を読んで判断する。

⚠️ **`flake.nix` は追跡先（`nixpkgs-unstable` など）を指したままで、遅延は
`flake.lock` の pin にしか現れない。** つまり素で `nix flake update` を叩けば
黙って先端に飛ぶ。だから **CI に `check` を置いて番人にする**（下の例）。

```yaml
- uses: DeterminateSystems/nix-installer-action@<pin>
- run: nix run 'github:pollenjp/dotfiles?dir=nix#flake-lock-age' -- check
```

日数をその場だけ変えるなら `--min-age-days N` か `FLAKE_MIN_RELEASE_AGE_DAYS`。
**遅延を伸ばすほど既知 CVE が未修正のまま残る期間も伸びる**ので、長くすれば安全に
なる種類の数字ではない。

### 猶予の例外 (release-age.nix)

セキュリティパッチが猶予 (7 日) より新しい公開にしか無いときは、`--min-age-days` で
上げたままにせず、**flake の隣 (`flake.nix` と同じディレクトリ) の `release-age.nix` に、
理由と日付つきの例外を書く。** `flake-lock-age` は `nix run` で呼んでもそこを読むので、
CI の `check` は手順を変えずに通り、例外が記録として残る (書かずに `update` すると、
7 日の決まりで直しの前の版へ戻りうる)。

```nix
# release-age.nix (flake.nix の隣)
{
  exceptions.all = [
    { date = "2026-10-23"; reason = "CVE-…: openssl 3.x.y の修正が 2026-10-23 の公開に入った"; }
  ];
}
```

```sh
nix run "${FLA}" -- update   # nixpkgs を date までの公開から選び直す
git add release-age.nix flake.lock
```

- 書けるのは `minimumReleaseAgeDays` (普段の日数) と `exceptions.all` だけ。`fromNixpkgs`・
  `fromUpstream` は道具を配る dotfiles の home 専用の欄で、書くと止まる
- `date` は `"YYYY-MM-DD"` (その日 Asia/Tokyo の終わりまで) か、時差を書いた timestamp
  (`"2026-10-23T18:20:00+09:00"`・`"…Z"`。その時刻まで)。`resolve`・`update` の
  `公開 … JST (… UTC)` の行から、JST の日付か、時刻に `+09:00` を付けて写す
- 時差の無い timestamp・今より先・暦に無い日付・空の `reason`・知らない欄は止まる
- 消し時は `date` + 猶予の日数のあと。`update`・`check` の出力に `何もしない (… 消してよい)`
  と出たら PR で消す
- 直したいのが flake に置いた単体のランタイム・CLI（node・pnpm など）なら、例外で nixpkgs ごと新しくする前に、その道具を
  mise へ移す（上の「既存の flake から mise へ移す」）。例外は閉包の全部を動かし、直しが nixpkgs の channel に入るまでは
  書いても効かない

根拠・新規リポジトリへの入れ方・例外の細部・効かない範囲 → `references/lock-age.md`

## `flake.lock` は必ず commit する

版を固定しているのは `flake.lock`。`PLANTUML_VERSION` のような明示の版指定は要らない。

lock が無いと、nix がその場で lock を書こうとする。書ける場所では先端の revision を掴んで遅延が外れ、
**store へコピーされる場所（store に写して配る skill など）では動かない**（store は read-only なので、lock を
書こうとして失敗する）。

```sh
nix run 'github:pollenjp/dotfiles?dir=nix#flake-lock-age' -- update
git add flake.lock
```

## script から devShell へ入り直す

呼ぶ側に `nix develop` を意識させないためのパターン。**印を付けて 1 回だけにする**
（devShell に入っても道具が揃わない場合の無限ループ防止）。

flake は `flake.nix` と `flake.lock` だけのディレクトリ（下の例では `<repo>/nix/`。script は
`<repo>/scripts/`）に置き、**`path:` と絶対パスで読む**。`exec nix develop "${repo_root}"` のような
素のパスは、Nix 2.34 までの nix などでは、git の repo の中で入り直すたびに repo 全体を `/nix/store` へ写す
（上の「flake を置く場所」）。

```bash
#!/usr/bin/env bash
set -eu -o pipefail

# 道具の flake は flake.nix と flake.lock だけのディレクトリに置き、path: で読む (素のパスは、
# nix によっては git の repo 全体を /nix/store へ写す)
flake_dir=$(cd -- "$(dirname -- "$0")/../nix" &>/dev/null && pwd -P) || {
  echo "道具の flake のディレクトリがありません: $(dirname -- "$0")/../nix" >&2
  exit 1
}

have() { command -v "$1" &>/dev/null; }

if ! have <tool>; then
  if [[ -z ${<TOOL>_REEXEC:-} ]] && have nix; then
    export <TOOL>_REEXEC=1
    exec nix develop "path:${flake_dir}" --command "$0" "$@"
  fi
  echo "<tool> が見つかりません。nix があれば devShell へ自動で入り直します。" >&2
  exit 1
fi
```

- 絶対パスにするのは、script をどこから呼んでも同じ flake を指すため（`path:` の相対パスは
  今のディレクトリから読まれる）
- `cd … && pwd -P` を `&&` でつなぐ（`;` でつなぐと、`cd` が落ちたときに今のディレクトリを
  flake として読む）

⚠️ **store に写したものへの symlink 越しに呼ぶ script（home-manager の `home.file` で
`~/.claude/skills/<名前>` を張る配り方など）では、`$0` のままだと flake の位置を見失う。**
symlink を `path:` へ渡すと、解決先を外部パス扱いされてこう落ちる。

```
error: access to absolute path '/nix/store/...' is forbidden in pure evaluation mode
```

`readlink -f "$0"` で実体まで解決してから親を取り、`path:` に渡す（symlink でなければ何も変わらないので、
いつも付けてよい）。skill に flake を持たせる場合の置き場と形は、この skill を配る
[pollenjp/agent-skills](https://github.com/pollenjp/agent-skills) の `CONTRIBUTING.md` の「skill に flake を持たせる」を参照。

## その他

mise の細部（script の雛形・trust・版の上げ方・CI（mise + 極小の nix）・flake から移す手順・Windows・
flake との使い分け）→ `references/mise.md`

`.env` の読み込み、git 追跡まわりの罠（素のパスと `path:` で写るもの。nix の版・lazy-trees ごとの表と
確かめ方）、たまった写しの片付け方、差分ビルドが無いこと、mise から flake へ移すとき、mise と flake の境目の罠
（Playwright の版・NixOS の nix-ld）→ `references/gotchas.md`

pin の遅延の根拠、新規リポジトリへの入れ方、猶予の例外 (release-age.nix)、効かない範囲
→ `references/lock-age.md`
