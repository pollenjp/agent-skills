#!/usr/bin/env bash
# shellcheck shell=bash
#
# 2 つの図から差分アニメーションを 1 本作る。
# 道具が PATH に無ければ、この skill の devShell へ入り直す。
set -eu -o pipefail

# ~/.claude/skills/<名前> は symlink なので、実体まで解決してから flake の
# 位置を決める。$0 のままだと nix が flake を見失う。skill のディレクトリは path: で読む
# (素のパスで読むと、skill を置いた git の repo 全体を /nix/store へ写す)。
skill_dir=$(
  cd -- "$(dirname -- "$(readlink -f -- "$0")")/.." &>/dev/null
  pwd -P
)

have() {
  command -v "$1" &>/dev/null
}

missing=()
for tool in node plantuml dot rsvg-convert ffmpeg; do
  have "${tool}" || missing+=("${tool}")
done

if ((${#missing[@]} > 0)); then
  # 印を付けて 1 回だけにする (devShell に入っても揃わないときの無限ループ防止)
  if [[ -z ${DIAGRAM_DIFF_ANIM_REEXEC:-} ]] && have nix; then
    export DIAGRAM_DIFF_ANIM_REEXEC=1
    exec nix develop "path:${skill_dir}" --command "$0" "$@"
  fi
  echo "見つからない道具: ${missing[*]}" >&2
  echo "nix があれば devShell へ自動で入り直します。" >&2
  exit 1
fi

exec node "${skill_dir}/scripts/anim-one.mjs" "$@"
