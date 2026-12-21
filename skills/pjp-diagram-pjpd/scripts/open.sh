#!/usr/bin/env bash
# shellcheck shell=bash
#
# 構成図の JSON を、読み込んだ状態の公開エディタ (pJPD / pollenjp/pjpd の GitHub Pages) でブラウザに開く。
# Windows (PowerShell) は隣の open.ps1。WSL ではこの script が open.ps1 に開くところを任せる。
#
#   open.sh [--lang ja|en] [--step <N>] [--print] [--base-url <URL>] [--max-url <字数>] <図>.json
#
# URL の形 (エディタとの約束。変えるときはエディタの側と揃える):
#   <base>?lang=ja#load=<payload>   payload = JSON のファイルのバイト列を gzip し、base64url (RFC 4648 §5。
#                                   + → -・/ → _・= の詰め物なし) にしたもの
#   <base>?lang=ja#file=<パス>       #load= の URL が上限を超えたときの保険。パスは encodeURIComponent した絶対パス。
#                                   エディタは「このファイルを読む」の帯とボタンを出し、ボタンでパスをクリップボードに
#                                   写してファイル選択を開く (ユーザーは欄に移って貼り、Enter。手は file_steps)
#   どちらの後ろにも &step=<N> を付けられる (--step)。N はエディタの手順のバーと同じ番号で、0 が図の全体、
#                                   1 から手順 (図の steps) の数までが手順。#file= ならファイルを選んだ後に効く
#
# オプション:
#   --lang ja|en       エディタの表示の言語 (既定 ja)
#   --step <N>         手順 N を開いた状態で開く (&step=N)。N は 0 から図の steps の数まで。範囲の外は開かずに止まる (2)
#   --print            開かずに、URL だけを stdout に出す (どちらの形にしたかは stderr)
#   --base-url <URL>   エディタの URL (既定 https://pollenjp.github.io/pjpd/。手元で試すとき用)
#   --max-url <字数>    #load= の URL の長さの上限。超えたら #file= にする (既定 32000)
#
# 開き方 (--print でないとき):
#   WSL                   powershell.exe で open.ps1 を打つ (既定のブラウザの exe を直に起こす。パスは \\wsl.localhost\… に替える)
#   macOS                 open
#   Linux のデスクトップ   xdg-open (DISPLAY か WAYLAND_DISPLAY があるとき)
#   画面の無いマシン       開かずに URL を出す。#file= が要る大きさなら、ブラウザの動くマシンにファイルを写して開き直すよう出す
#   (テスト用: 環境変数 PJPD_OPENER=none|xdg|mac|wsl で開き方を決め打ちできる。旧 PJP_ARCH_EDITOR_OPENER にもフォールバック)
#
# #file= で開くときは、写せればパスをクリップボードにも入れる (wl-copy・xclip・xsel・pbcopy)。
# 図の JSON のトップに editor が無ければ、stderr に注意を 1 行出す (開くのは止めない)。
#
# 終了コード: 0 開いた・URL を出した / 1 開けなかった (JSON として読めないなど) / 2 引数の誤り (--step が図の手順の外も) /
#             3 画面の無いマシンで #file= が要る大きさだった (URL は出さない)
#
# 上限の既定 32000 は、Windows の CreateProcess のコマンド行の上限 32,767 字に収まる値。Linux の 1 引数の上限
# (MAX_ARG_STRLEN = 131,072 バイト) とブラウザ (Chromium は 2 MB まで) はもっと長く通すが、確かめていない経路
# (xdg-open の先の portal・snap など) もあるので、どの開き方でも同じ値にしている。

set -eu -o pipefail

here=$(cd -- "$(dirname -- "$0")" &>/dev/null && pwd -P)
# devShell へ入り直すときに渡し直す (引数を読むと shift で消える)
orig_args=("$@")

default_base_url='https://pollenjp.github.io/pjpd/'
default_max_url=32000
url_head_len=100

have() {
  command -v "$1" &>/dev/null
}

usage() {
  sed -n '7p' "$0" | sed 's/^# \{0,1\}//'
  echo "詳しくは ${here}/open.sh の頭のコメント"
}

die_usage() {
  echo "open.sh: $1" >&2
  usage >&2
  exit 2
}

# 3 桁ごとに , を入れる (表示用)
commas() {
  local n=$1 out=''
  while ((${#n} > 3)); do
    out=",${n: -3}${out}"
    n=${n:0:${#n}-3}
  done
  printf '%s%s\n' "${n}" "${out}"
}

# encodeURIComponent 相当 (英数字と -._~ のほかを UTF-8 のバイトごとに %XX にする)
urlencode() {
  local LC_ALL=C
  local s=$1 out='' c n i hex
  for ((i = 0; i < ${#s}; i++)); do
    c=${s:i:1}
    case ${c} in
      [A-Za-z0-9._~-]) out+=${c} ;;
      *)
        printf -v n '%d' "'${c}"
        if ((n < 0)); then
          n=$((n + 256))
        fi
        printf -v hex '%%%02X' "${n}"
        out+=${hex}
        ;;
    esac
  done
  printf '%s\n' "${out}"
}

# ファイルの中身を gzip して base64url にする (改行も = の詰め物も無い 1 行)
payload_of() {
  gzip -9 -n -c -- "$1" | base64 | tr -d '\n=' | tr '+/' '-_'
}

is_wsl() {
  [[ -n ${WSL_DISTRO_NAME:-} ]] && return 0
  [[ -r /proc/sys/kernel/osrelease ]] && grep -qi microsoft /proc/sys/kernel/osrelease
}

detect_opener() {
  local override=${PJPD_OPENER:-${PJP_ARCH_EDITOR_OPENER:-}}
  if [[ -n ${override} ]]; then
    printf '%s\n' "${override}"
  elif is_wsl && have powershell.exe && have wslpath; then
    echo wsl
  elif [[ $(uname -s) == Darwin ]]; then
    echo mac
  elif [[ -n ${DISPLAY:-}${WAYLAND_DISPLAY:-} ]] && have xdg-open; then
    echo xdg
  else
    echo none
  fi
}

# パスをクリップボードに入れる。入れられたら 0
copy_to_clipboard() {
  local text=$1
  if [[ -n ${WAYLAND_DISPLAY:-} ]] && have wl-copy; then
    printf '%s' "${text}" | wl-copy &>/dev/null
  elif [[ -n ${DISPLAY:-} ]] && have xclip; then
    printf '%s' "${text}" | xclip -selection clipboard &>/dev/null
  elif [[ -n ${DISPLAY:-} ]] && have xsel; then
    printf '%s' "${text}" | xsel --clipboard --input &>/dev/null
  elif have pbcopy; then
    printf '%s' "${text}" | pbcopy &>/dev/null
  else
    return 1
  fi
}

##########
# 引数   #
##########

lang=ja
step=''
step_given=0
print_only=0
base_url=${default_base_url}
max_url=''
json_path=''
while [[ $# -gt 0 ]]; do
  case $1 in
    --lang)
      [[ $# -ge 2 ]] || die_usage '--lang に値がありません'
      lang=$2
      shift 2
      ;;
    --lang=*)
      lang=${1#*=}
      shift
      ;;
    --step)
      [[ $# -ge 2 ]] || die_usage '--step に値がありません'
      step=$2
      step_given=1
      shift 2
      ;;
    --step=*)
      step=${1#*=}
      step_given=1
      shift
      ;;
    --print)
      print_only=1
      shift
      ;;
    --base-url)
      [[ $# -ge 2 ]] || die_usage '--base-url に値がありません'
      base_url=$2
      shift 2
      ;;
    --base-url=*)
      base_url=${1#*=}
      shift
      ;;
    --max-url)
      [[ $# -ge 2 ]] || die_usage '--max-url に値がありません'
      max_url=$2
      shift 2
      ;;
    --max-url=*)
      max_url=${1#*=}
      shift
      ;;
    -h | --help)
      usage
      exit 0
      ;;
    --)
      shift
      break
      ;;
    -*) die_usage "知らないオプションです: $1" ;;
    *)
      [[ -z ${json_path} ]] || die_usage "図の JSON は 1 つだけ渡してください: ${json_path} と $1"
      json_path=$1
      shift
      ;;
  esac
done
if [[ $# -gt 0 ]]; then
  [[ -z ${json_path} && $# -eq 1 ]] || die_usage '図の JSON は 1 つだけ渡してください'
  json_path=$1
fi
[[ -n ${json_path} ]] || die_usage '図の JSON のパスを渡してください'
case ${lang} in
  ja | en) ;;
  *) die_usage "--lang は ja か en です: ${lang}" ;;
esac
if [[ ${step_given} -eq 1 && ! ${step} =~ ^(0|[1-9][0-9]{0,8})$ ]]; then
  die_usage "--step は 0 以上の整数です: ${step}"
fi
if [[ -n ${max_url} && ! ${max_url} =~ ^[1-9][0-9]*$ ]]; then
  die_usage "--max-url は正の整数です: ${max_url}"
fi
max_url_given=0
if [[ -n ${max_url} ]]; then
  max_url_given=1
fi
max_url=${max_url:-${default_max_url}}

######################
# JSON を確かめる     #
######################

if [[ ! -f ${json_path} ]]; then
  echo "open.sh: 図の JSON がありません: ${json_path}" >&2
  exit 1
fi

abs_dir=$(cd -- "$(dirname -- "${json_path}")" &>/dev/null && pwd -P)
abs_path=${abs_dir}/$(basename -- "${json_path}")

# JSON として読めるかとトップの editor・steps の長さを、隣の純 Go ツール (cmd/check_json) か jq で見る。
# どちらも無ければ、この skill を置いた repo の mise.toml か道具の flake (scripts/ から 3 つ上の nix/。
# skills/<名前>/scripts/ の形の repo の clone から打ったときだけある) へ入り直す。plugin などで別の所に
# 配った skill には nix/ が無いので、入り直さずに go か jq を入れるよう出す
have_go_check() {
  have go && [[ -f ${here}/go.mod && -f ${here}/cmd/check_json/main.go ]]
}

if ! have_go_check && ! have jq; then
  if [[ -f ${here}/go.mod && -f ${here}/../../../mise.toml && -z ${PJPD_OPEN_MISE_REEXEC:-} ]] && have mise; then
    repo_dir=$(cd -- "${here}/../../.." &>/dev/null && pwd -P) || repo_dir=""
    if [[ -n ${repo_dir} ]]; then
      export PJPD_OPEN_MISE_REEXEC=1
      exec mise exec -C "${repo_dir}" -- "$0" "${orig_args[@]}"
    fi
  fi
  flake_dir=""
  if [[ -f ${here}/../../../nix/flake.nix ]]; then
    # cd を && でつなぐ (; でつなぐと、cd が落ちたときに今のディレクトリを flake として読む)
    flake_dir=$(cd -- "${here}/../../../nix" &>/dev/null && pwd -P) || flake_dir=""
  fi
  reexec=${PJPD_OPEN_REEXEC:-${PJP_ARCH_EDITOR_OPEN_REEXEC:-}}
  if [[ -n ${flake_dir} && -z ${reexec} ]] && have nix; then
    export PJPD_OPEN_REEXEC=1
    exec nix develop "path:${flake_dir}" --command "$0" "${orig_args[@]}"
  fi
  if [[ -n ${flake_dir} && -z ${reexec} ]]; then
    echo "open.sh: JSON を確かめる go も jq も見つかりません。go か jq を入れてください (nix があれば ${flake_dir} の devShell へ入り直します)" >&2
  else
    echo "open.sh: JSON を確かめる go も jq も見つかりません。go か jq を入れてください" >&2
  fi
  exit 1
fi

has_editor=0
n_steps=0
if have_go_check; then
  if ! check_out=$(CGO_ENABLED=0 go -C "${here}" tool check_json "${abs_path}" 2>&1); then
    echo "open.sh: JSON として読めないので開きません: ${json_path}" >&2
    printf '%s\n' "${check_out##*$'\n'}" >&2
    exit 1
  fi
  read -r has_editor n_steps <<<"${check_out}"
else
  # shellcheck disable=SC2016 # jq の式
  jq_expr='[inputs] | if length != 1 then error("single JSON value required") else .[0] | "\(if type == "object" and has("editor") then 1 else 0 end) \(if type == "object" and (.steps | type) == "array" then (.steps | length) else 0 end)" end'
  if ! check_out=$(jq -n -r "${jq_expr}" -- "${abs_path}" 2>/dev/null); then
    echo "open.sh: JSON として読めないので開きません: ${json_path}" >&2
    exit 1
  fi
  read -r has_editor n_steps <<<"${check_out}"
fi

# --step は図の手順の数 (steps の長さ。配列でなければ 0) までに限る。エディタも範囲の外はエラーにするので、開く前に止める
if [[ -n ${step} ]]; then
  if ((step > n_steps)); then
    if ((n_steps == 0)); then
      die_usage "--step ${step} は使えません。この図には手順 (steps) がありません: ${json_path}"
    fi
    die_usage "--step ${step} は使えません。0 (全体) から ${n_steps} (手順の数) までにしてください: ${json_path}"
  fi
fi

################
# URL を作る    #
################

if [[ ${base_url} == *\?* ]]; then
  page_url="${base_url}&lang=${lang}"
else
  page_url="${base_url}?lang=${lang}"
fi

opener=none
if [[ ${print_only} -eq 0 ]]; then
  opener=$(detect_opener)
fi

# WSL は Windows の側の open.ps1 に開くところを任せる (既定のブラウザの解き方と Set-Clipboard は open.ps1 にある)
if [[ ${opener} == wsl ]]; then
  ps_args=(-NoProfile -ExecutionPolicy Bypass -File "$(wslpath -w "${here}/open.ps1")"
  -Lang "${lang}" -BaseUrl "${base_url}")
  if [[ -n ${step} ]]; then
    ps_args+=(-Step "${step}")
  fi
  if [[ ${max_url_given} -eq 1 ]]; then
    ps_args+=(-MaxUrl "${max_url}")
  fi
  exec powershell.exe "${ps_args[@]}" "$(wslpath -w "${abs_path}")"
fi

# 図の JSON のトップには editor (エディタの名前・repo・license) を書く (references/json-format.md の「editor」)。
# JSON だけを渡された人が、どのエディタで開くものかとエディタの license を辿れるようにするため。
# エディタは editor の有無によらず読むので、無くても止めず、終了コードも変えず、ファイルも書き換えない。注意だけ出す
# (WSL は上で open.ps1 に任せ、そちらが出す)
if [[ ${has_editor} -eq 0 ]]; then
  json_format_md=$(cd -- "${here}/../references" &>/dev/null && pwd -P)/json-format.md
  echo "open.sh: 注意: ${abs_path} のトップに editor がありません。先頭に \"editor\": {\"name\": \"pJPD\", \"url\": \"https://github.com/pollenjp/pjpd\", \"license\": \"MIT\"} を足してください (${json_format_md} の「editor」)" >&2
fi

# 元の JSON は保存先にファイルで持つ (SKILL.md の (a))。URL はブラウザの履歴にしか残らず、相談で図を直すときも、
# ユーザーが何日も後に同じ図に戻るときも、元のファイルが要る。外のファイル (scratchpad など) でも止めはせず、注意だけ出す
save_root="${HOME}/.cache/pjp-diagram-pjpd"
save_root_real=$(cd -- "${save_root}" &>/dev/null && pwd -P) || save_root_real=${save_root}
case ${abs_path} in
  "${save_root}"/* | "${save_root_real}"/*) ;;
  *)
    echo "open.sh: 注意: ${abs_path} は保存先 (${save_root}/<id>/<id>.json) の外にあります。開いた後も、元の JSON を保存先に置いてください (URL はブラウザの履歴にしか残らない)" >&2
    ;;
esac

# &step=N は #load= と #file= のどちらにも付け、URL の長さにも数える
step_part=''
if [[ -n ${step} ]]; then
  step_part="&step=${step}"
fi

load_url="${page_url}#load=$(payload_of "${abs_path}")${step_part}"
load_len=${#load_url}

# #file= に渡すパスは、ブラウザの動くマシンから見たパス (WSL なら \\wsl.localhost\…)
url_path=${abs_path}
if [[ ${print_only} -eq 1 ]] && is_wsl && have wslpath; then
  url_path=$(wslpath -w "${abs_path}")
fi

if ((load_len <= max_url)); then
  mode='load'
  url=${load_url}
  why="URL $(commas "${load_len}") 字 ≦ 上限 $(commas "${max_url}") 字"
else
  mode='file'
  url="${page_url}#file=$(urlencode "${url_path}")${step_part}"
  why="#load= の URL が $(commas "${load_len}") 字で、上限 $(commas "${max_url}") 字を超えた"
fi

if [[ ${print_only} -eq 1 ]]; then
  echo "開き方: #${mode}= (${why})" >&2
  printf '%s\n' "${url}"
  exit 0
fi

show_url() {
  if ((${#url} > url_head_len)); then
    echo "URL: ${url:0:url_head_len}… (全 $(commas "${#url}") 字。全体は --print で出る)"
  else
    echo "URL: ${url}"
  fi
}

# ファイル選択は開いた直後に一覧へ focus があり、そのまま貼っても入らない。パスを打てる欄へ移る手を添える。
# Windows (WSL も) は open.ps1 が出す (Alt+N)。ここに来るのは Linux と macOS で、どちらも Windows ほどは確かめていない
file_steps() {
  case ${opener} in
    mac)
      echo "ブラウザに出る帯の「このファイルを読む」のボタンを押し、開いたファイル選択で Cmd+Shift+G (場所の欄に移る) → Cmd+V → Enter を押してください。"
      ;;
    *)
      echo "ブラウザに出る帯の「このファイルを読む」のボタンを押し、開いたファイル選択で Ctrl+L (場所の欄に移る) → Ctrl+V → Enter を押してください。"
      ;;
  esac
}

case ${opener} in
  none)
    if [[ ${mode} == file ]]; then
      echo "開き方: なし (画面の無いマシン。${why})"
      echo "#file= のパス (${abs_path}) はこのマシン ($(uname -n)) のもので、ほかのマシンのブラウザでは選べません。"
      echo "ブラウザの動くマシンにファイルを写し、そこで open.sh (Windows は open.ps1) を打ち直してください。"
      exit 3
    fi
    echo "開き方: なし (画面の無いマシン。ブラウザで次の URL を開いてください。${why})"
    printf '%s\n' "${url}"
    exit 0
    ;;
  xdg)
    # xdg-open はブラウザが閉じるまで返らないことがあるので、裏に回して切り離す
    nohup xdg-open "${url}" </dev/null &>/dev/null &
    disown
    ;;
  mac)
    open "${url}"
    ;;
  *)
    echo "open.sh: 知らない開き方です (PJPD_OPENER): ${opener}" >&2
    exit 2
    ;;
esac

echo "開き方: #${mode}= (${why}。${opener} で開いた)"
show_url
if [[ ${mode} == file ]]; then
  if copy_to_clipboard "${abs_path}"; then
    echo "パス: ${abs_path} (クリップボードにも入れた)"
  else
    echo "パス: ${abs_path}"
  fi
  file_steps
fi
