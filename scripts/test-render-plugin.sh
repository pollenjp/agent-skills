#!/usr/bin/env bash
# shellcheck shell=bash
# shellcheck disable=SC2016 # 作り物・期待の字・壊し方の文は ${…} を字のまま書く
#
# scripts/render-plugin.sh と scripts/check-plugin.sh を、作り物の skill で確かめる。
#
#   scripts/test-render-plugin.sh
#
# ## 確かめること
#
#   render-plugin.sh
#     - metadata の pjp-targets に claude を含まない skill は出さず、ほかは skills/<pjp- を外した名前>/ に出す
#     - plugin.json・README.md・LICENSE を出し、plugin.json に version を書かない。README.md には plugin/README.md の印の行
#       (<name>.LINT.IfChange / ThenChange) を写さない
#     - frontmatter の name から pjp- を外す
#     - SKILL.md と references/**/*.md の条件ブロックを claude の側だけ残し、@SKILL_DIR@ を ${CLAUDE_SKILL_DIR} の字にする
#     - @host は条件を全部 off で、@private は public の側で決め、@include は中身を入れる (入れた中身の名前も pjp: にする)
#     - plugin に入る skill の名前 pjp-<名前> を pjp:<名前> にし、パスの一部 (skills/pjp-beta/・Windows の
#       %LOCALAPPDATA%\pjp-beta\)・続きのある名前 (pjp-beta-extra・pjp-betax・pjp-beta.md)・plugin に入らない skill の名前
#       (pjp-gamma) は替えない
#     - references/ の md に ${CLAUDE_SKILL_DIR} が残る skill の SKILL.md にだけ、読み替えの 1 行を足す
#     - scripts/・assets/・flake.nix・.npmrc を写し、実行の bit を残す。tests/ と result は写さない
#     - 前に render した出力先は消して作り直し、前に render したものでない空でないディレクトリには出さない
#     - frontmatter の name が pjp-<ディレクトリの名前> でない skill があれば止まる
#   check-plugin.sh
#     - render した出力を通す
#     - @SKILL_DIR@・条件ブロックの行 (@host・@private も)・@include の行・pjp-<plugin に入る skill>・plugin に無い
#       ${CLAUDE_SKILL_DIR}/<パス>・plugin.json の version・frontmatter の name の食い違い・実行できなくなった script・印の行
#       (文書・雛形・README.md) を落とす
#     - 置き字の <name> で書いた印の例は落とさない
#   scripts/lib/common.sh の marker_line_re
#     - check_ifchange.py (pjp-ref-review-builder の雛形) の COMMENT_STYLES の、どの開きで書いた印の行にも当たる
#
# 作り物は一時ディレクトリに作り、repo は汚さない。dotfiles の agent-render.sh は scripts/dotfiles-rev の commit のものを使う。

set -eu -o pipefail

# shellcheck source=lib/common.sh
source "$(dirname -- "${BASH_SOURCE[0]}")/lib/common.sh"

reexec_in_devshell git jq yq python3 -- "$@"

render=${repo_root}/scripts/render-plugin.sh
check=${repo_root}/scripts/check-plugin.sh
export AGENT_SKILLS_NO_CLAUDE_VALIDATE=1

work=$(mktemp -d "${TMPDIR:-/tmp}/test-render-plugin.XXXXXX")
work=$(cd -- "${work}" && pwd -P)
trap 'rm -rf -- "${work}"' EXIT

passed=0
failed=0
ok() {
  passed=$((passed + 1))
  echo "  ok   $1"
}
ng() {
  failed=$((failed + 1))
  echo "  FAIL $1"
  if [[ -n ${2:-} ]]; then
    printf '%s\n' "$2" | sed 's/^/       | /'
  fi
}

# expect <説明> <コマンド…>: コマンドが成功すれば ok
expect() {
  local what=$1
  shift
  if "$@"; then
    ok "${what}"
  else
    ng "${what}"
  fi
}

has() { grep -qF -- "$2" "$1"; }
lacks() { ! grep -qF -- "$2" "$1"; }

##########
# 作り物 #
##########

src=${work}/skills
mkdir -p "${src}/pjp-alpha/references/deep" "${src}/pjp-alpha/references/parts" "${src}/pjp-alpha/scripts" \
  "${src}/pjp-alpha/assets" "${src}/pjp-alpha/tests" "${src}/pjp-beta" "${src}/pjp-gamma"

cat >"${src}/pjp-alpha/SKILL.md" <<'EOS'
---
name: pjp-alpha
description: >-
  alpha を使うときに読む。pjp-beta と一緒に使う
metadata:
  pjp-pack: diagram
---

# pjp-alpha

`@SKILL_DIR@/scripts/run.sh` を流す。

<!-- @agent: claude -->
claude だけの文。
<!-- @else -->
ほかのエージェントの文。
<!-- @end -->

<!-- @host: onePassword -->
1Password を使うホストの文。
<!-- @else -->
1Password を使わないホストの文。
<!-- @end -->

<!-- @host: devTracker -->
Dev Tracker を使うホストの文。
<!-- @end -->

<!-- @private -->
private な正本から配るときだけの文。
<!-- @else -->
public な写しの文。
<!-- @end -->

<!-- @include: references/parts/shared.md -->

`pjp-beta` skill と「pjp-beta」を読む。pjp-gamma は plugin に入らない。
パス skills/pjp-beta/SKILL.md・pjp-beta-extra・pjp-betax・pjp-beta.md は替えない。文の終わりの pjp-beta.
Windows のパス %LOCALAPPDATA%\pjp-beta\<id>.json・\\wsl.localhost\x\.cache\pjp-beta\…・C:\tools\pjp-beta・相対の pjp-beta\data.json も替えない。

```sh
@SKILL_DIR@/scripts/run.sh --help
```

詳しくは `references/guide.md`。
EOS

cat >"${src}/pjp-alpha/references/guide.md" <<'EOS'
# guide

`@SKILL_DIR@/assets/a.txt` を開く。

<!-- @agent: agy -->
agy だけの文。
<!-- @end -->

<!-- @host: !onePassword -->
references の 1Password を使わないホストの文。
<!-- @end -->

pjp-beta を見る。
EOS

cat >"${src}/pjp-alpha/references/parts/shared.md" <<'EOS'
@include で入れた、pjp-beta と共通の文。
EOS

cat >"${src}/pjp-alpha/references/deep/note.md" <<'EOS'
pjp-alpha の深い所。
EOS
printf 'data\n' >"${src}/pjp-alpha/references/deep/data.txt"
printf '#!/usr/bin/env bash\necho run\n' >"${src}/pjp-alpha/scripts/run.sh"
chmod +x "${src}/pjp-alpha/scripts/run.sh"
printf 'a\n' >"${src}/pjp-alpha/assets/a.txt"
printf '{ outputs = _: { }; }\n' >"${src}/pjp-alpha/flake.nix"
printf 'min-release-age=7\n' >"${src}/pjp-alpha/.npmrc"
printf '#!/usr/bin/env bash\n' >"${src}/pjp-alpha/tests/t.sh"
ln -s /nonexistent "${src}/pjp-alpha/result"

cat >"${src}/pjp-beta/SKILL.md" <<'EOS'
---
name: pjp-beta
description: beta を使うときに読む
---

# pjp-beta

pjp-alpha を先に読む。
EOS

cat >"${src}/pjp-gamma/SKILL.md" <<'EOS'
---
name: pjp-gamma
description: gamma を使うときに読む
metadata:
  pjp-targets: agy
---

# pjp-gamma
EOS

##########
# render #
##########

echo "render-plugin.sh"
dist=${work}/dist
if ! render_log=$(bash "${render}" --skills "${src}" --out "${dist}" 2>&1); then
  ng "作り物を render できる" "${render_log}"
  echo "${passed} passed, $((failed)) failed"
  exit 1
fi
ok "作り物を render できる"

a=${dist}/skills/alpha
expect "plugin.json を出し、name は pjp" test "$(jq -r .name "${dist}/.claude-plugin/plugin.json")" = pjp
expect "plugin.json に version を書かない" test "$(jq -r 'has("version")' "${dist}/.claude-plugin/plugin.json")" = false
expect "README.md と LICENSE を出す" test -f "${dist}/README.md" -a -f "${dist}/LICENSE"
expect "(前提) plugin/README.md に印の行がある" grep -qE -- "${marker_line_re}" "${repo_root}/plugin/README.md"
expect "README.md に plugin/README.md の印の行を写さない" lacks "${dist}/README.md" ".LINT."
expect "README.md に plugin/README.md の印の外の行は写す" has "${dist}/README.md" "/plugin install pjp@pollenjp-agent-skills"
expect "alpha と beta を pjp- を外した名前で出す" test -f "${a}/SKILL.md" -a -f "${dist}/skills/beta/SKILL.md"
expect "pjp-targets に claude の無い gamma は出さない" test ! -e "${dist}/skills/gamma" -a ! -e "${dist}/skills/pjp-gamma"
expect "pjp- で始まるディレクトリを出さない" test -z "$(find "${dist}/skills" -maxdepth 1 -name 'pjp-*')"
expect "frontmatter の name から pjp- を外す" has "${a}/SKILL.md" "name: alpha"
expect "description の名前も pjp: にする" has "${a}/SKILL.md" "pjp:beta と一緒に使う"
expect "@SKILL_DIR@ を \${CLAUDE_SKILL_DIR} にする (本文)" has "${a}/SKILL.md" '`${CLAUDE_SKILL_DIR}/scripts/run.sh` を流す'
expect "@SKILL_DIR@ を \${CLAUDE_SKILL_DIR} にする (code block)" has "${a}/SKILL.md" '${CLAUDE_SKILL_DIR}/scripts/run.sh --help'
expect "@SKILL_DIR@ を残さない" lacks "${a}/SKILL.md" "@SKILL_DIR@"
expect "条件ブロックは claude の側を残す" has "${a}/SKILL.md" "claude だけの文。"
expect "条件ブロックのほかの側を消す" lacks "${a}/SKILL.md" "ほかのエージェントの文。"
expect "条件ブロックの行を残さない" lacks "${a}/SKILL.md" "<!-- @"
expect "@host は条件を全部 off で決める (! の側を出す)" has "${a}/SKILL.md" "1Password を使わないホストの文。"
expect "@host の on の側を出さない" lacks "${a}/SKILL.md" "1Password を使うホストの文。"
expect "@host: devTracker の文を出さない" lacks "${a}/SKILL.md" "Dev Tracker を使うホストの文。"
expect "@private は public の側を出す" has "${a}/SKILL.md" "public な写しの文。"
expect "@private の private の側を出さない" lacks "${a}/SKILL.md" "private な正本から配るときだけの文。"
expect "@include の中身を入れ、中身の名前も pjp: にする" has "${a}/SKILL.md" "@include で入れた、pjp:beta と共通の文。"
expect "references の @host も条件を全部 off で決める" has "${a}/references/guide.md" "references の 1Password を使わないホストの文。"
expect "plugin に入る skill の名前を pjp: にする" has "${a}/SKILL.md" '`pjp:beta` skill と「pjp:beta」を読む'
expect "plugin に入らない skill の名前は替えない" has "${a}/SKILL.md" "pjp-gamma は plugin に入らない"
expect "パスの一部・続きのある名前は替えない" has "${a}/SKILL.md" "パス skills/pjp-beta/SKILL.md・pjp-beta-extra・pjp-betax・pjp-beta.md は替えない"
expect "文の終わりの . の前の名前は替える" has "${a}/SKILL.md" "文の終わりの pjp:beta."
expect "Windows の \\ で区切ったパスの一部は替えない" has "${a}/SKILL.md" 'Windows のパス %LOCALAPPDATA%\pjp-beta\<id>.json・\\wsl.localhost\x\.cache\pjp-beta\…・C:\tools\pjp-beta・相対の pjp-beta\data.json も替えない'
expect "references の @SKILL_DIR@ も \${CLAUDE_SKILL_DIR} にする" has "${a}/references/guide.md" '`${CLAUDE_SKILL_DIR}/assets/a.txt` を開く'
expect "references の条件ブロックも展開する" lacks "${a}/references/guide.md" "agy だけの文。"
expect "references の名前も pjp: にする" has "${a}/references/guide.md" "pjp:beta を見る"
expect "references の下のディレクトリの md も直す" has "${a}/references/deep/note.md" "pjp:alpha の深い所"
expect "references の md でないファイルを写す" test -f "${a}/references/deep/data.txt"
expect "references に \${CLAUDE_SKILL_DIR} が残る skill に読み替えの 1 行を足す" has "${a}/SKILL.md" "> references/ の文書の中の変数 CLAUDE_SKILL_DIR"
expect "読み替えの 1 行は SKILL.md に 1 回だけ" test "$(grep -cF 'references/ の文書の中の変数 CLAUDE_SKILL_DIR' "${a}/SKILL.md")" = 1
expect "references の無い skill には足さない" lacks "${dist}/skills/beta/SKILL.md" "references/ の文書の中の変数"
expect "beta の本文の名前も pjp: にする" has "${dist}/skills/beta/SKILL.md" "pjp:alpha を先に読む"
expect "scripts/ を写し、実行の bit を残す" test -x "${a}/scripts/run.sh"
expect "assets/・flake.nix・.npmrc を写す" test -f "${a}/assets/a.txt" -a -f "${a}/flake.nix" -a -f "${a}/.npmrc"
expect "tests/ を写さない" test ! -e "${a}/tests"
expect "result (nix build の symlink) を写さない" test ! -e "${a}/result" -a ! -L "${a}/result"

# 前に render した出力先は作り直す
touch "${dist}/stray.txt" "${a}/stray.txt"
if bash "${render}" --skills "${src}" --out "${dist}" >/dev/null 2>&1 && [[ ! -e ${dist}/stray.txt && ! -e ${a}/stray.txt ]]; then
  ok "前に render した出力先は中を消して作り直す"
else
  ng "前に render した出力先は中を消して作り直す"
fi

other=${work}/other
mkdir -p "${other}"
touch "${other}/keep.txt"
if bash "${render}" --skills "${src}" --out "${other}" >/dev/null 2>&1; then
  ng "前に render したものでない空でないディレクトリには出さない"
else
  if [[ -f ${other}/keep.txt ]]; then
    ok "前に render したものでない空でないディレクトリには出さない"
  else
    ng "前に render したものでない空でないディレクトリには出さない" "keep.txt が消えた"
  fi
fi

bad=${work}/bad-skills
mkdir -p "${bad}/pjp-delta"
printf -- '---\nname: delta\ndescription: d\n---\n\n# delta\n' >"${bad}/pjp-delta/SKILL.md"
if bad_log=$(bash "${render}" --skills "${bad}" --out "${work}/bad-dist" 2>&1); then
  ng "frontmatter の name が pjp-<ディレクトリの名前> でなければ止まる" "${bad_log}"
else
  ok "frontmatter の name が pjp-<ディレクトリの名前> でなければ止まる"
fi

#########
# check #
#########

echo "check-plugin.sh"
if check_log=$(bash "${check}" "${dist}" --src "${src}" 2>&1); then
  ok "render した出力を通す"
else
  ng "render した出力を通す" "${check_log}"
fi

# broken <説明> <壊し方 (eval する文。$d が写した出力)>: 写した出力を壊すと check が落ちる
broken() {
  local what=$1 how=$2 d
  d=$(mktemp -d "${work}/broken.XXXXXX")
  cp -a "${dist}/." "${d}/"
  eval "${how}"
  if bash "${check}" "${d}" --src "${src}" >/dev/null 2>&1; then
    ng "${what}"
  else
    ok "${what}"
  fi
}

broken "@SKILL_DIR@ が残れば落とす" 'printf "@SKILL_DIR@/x\n" >>"${d}/skills/beta/SKILL.md"'
broken "条件ブロックの行が残れば落とす" 'printf "<!-- @agent: claude -->\nx\n<!-- @end -->\n" >>"${d}/skills/beta/SKILL.md"'
broken "@host の行が残れば落とす" 'printf "<!-- @host: onePassword -->\n" >>"${d}/skills/beta/SKILL.md"'
broken "@private の行が残れば落とす" 'printf "<!-- @private -->\n" >>"${d}/skills/alpha/references/guide.md"'
broken "@include の行が残れば落とす" 'printf "<!-- @include: parts/x.md -->\n" >>"${d}/skills/beta/SKILL.md"'
broken "plugin に入る skill の名前が pjp- のままなら落とす" 'printf "pjp-alpha を読む\n" >>"${d}/skills/beta/SKILL.md"'
broken "plugin に無い \${CLAUDE_SKILL_DIR}/<パス> を落とす" 'printf "\${CLAUDE_SKILL_DIR}/tests/run.sh を流す\n" >>"${d}/skills/alpha/SKILL.md"'
broken "plugin.json に version があれば落とす" 'jq ". + {version: \"1.0.0\"}" "${dist}/.claude-plugin/plugin.json" >"${d}/.claude-plugin/plugin.json"'
broken "frontmatter の name がディレクトリの名前と違えば落とす" 'sed -i.bak "s/^name: beta$/name: pjp-beta/" "${d}/skills/beta/SKILL.md" && rm -f "${d}/skills/beta/SKILL.md.bak"'
broken "正本で実行できる script が実行できなければ落とす" 'chmod -x "${d}/skills/alpha/scripts/run.sh"'
broken "tests/ を写していれば落とす" 'mkdir -p "${d}/skills/alpha/tests"'
broken "読み替えの 1 行が無ければ落とす" 'grep -vF "references/ の文書の中の変数" "${dist}/skills/alpha/SKILL.md" >"${d}/skills/alpha/SKILL.md"'
broken "skill の文書に印の行があれば落とす" 'printf "<!-- foo.LINT.IfChange(a) -->\nx\n<!-- foo.LINT.ThenChange(b.md:a) -->\n" >>"${d}/skills/beta/SKILL.md"'
broken "雛形 (assets/) に印の行があれば落とす" 'printf "  # foo.LINT.ThenChange(a.md:a)\n" >>"${d}/skills/alpha/assets/a.txt"'
broken "README.md に印の行があれば落とす" 'printf "<!--foo.LINT.IfChange(a)-->\n" >>"${d}/README.md"'

# 置き字の <name> で書いた印の例 (決まりを説明する文書のもの) は落とさない
fine=$(mktemp -d "${work}/fine.XXXXXX")
cp -a "${dist}/." "${fine}/"
printf '```text\n// <name>.LINT.IfChange(<塊の名前>)\n<!-- <name>.LINT.ThenChange(<パス>:<塊の名前>) -->\n```\n' >>"${fine}/skills/alpha/references/guide.md"
if bash "${check}" "${fine}" --src "${src}" >/dev/null 2>&1; then
  ok "置き字の <name> で書いた印の例は落とさない"
else
  ng "置き字の <name> で書いた印の例は落とさない"
fi

# marker_line_re は、印を数える check_ifchange.py の COMMENT_STYLES (開きの並び) と同じ開きを読む。開きを足したのに
# marker_line_re を直し忘れると、その形の印が plugin に残っても check-plugin.sh が見逃すので、両方を読んで比べる
checker=${repo_root}/skills/pjp-ref-review-builder/assets/review-skill/scripts/check_ifchange.py
mapfile -t openers < <(
  python3 -I - "${checker}" <<'PY'
import ast
import sys

tree = ast.parse(open(sys.argv[1], encoding="utf-8").read())
for node in tree.body:
    if isinstance(node, ast.Assign) and any(getattr(t, "id", "") == "COMMENT_STYLES" for t in node.targets):
        for start, _end in ast.literal_eval(node.value):
            print(start)
PY
)
missed=()
for opener in ${openers[@]+"${openers[@]}"}; do
  for line in "${opener} foo.LINT.IfChange(a)" "  ${opener}foo.LINT.ThenChange(b.md:a)"; do
    [[ ${line} =~ ${marker_line_re} ]] || missed+=("${line}")
  done
done
if ((${#openers[@]} > 0 && ${#missed[@]} == 0)); then
  ok "marker_line_re は COMMENT_STYLES のどの開き (${openers[*]}) で書いた印の行にも当たる"
else
  ng "marker_line_re は COMMENT_STYLES のどの開きで書いた印の行にも当たる" "開き: ${openers[*]:-(読めない)} / 当たらない行: ${missed[*]:-}"
fi

echo "${passed} passed, ${failed} failed"
((failed == 0))
