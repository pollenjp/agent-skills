# 文書の中の、plugin に入る skill の名前 pjp-<名前> を見つける。替える側 (replace) と確かめる側 (report) が同じ決まりで
# 名前を数えるように、決まりをこのファイル 1 つに持つ。
#
#   LC_ALL=C awk -v names="<名前> <名前>…" -v mode=replace -f skill-refs.awk <file>   pjp-<名前> を pjp:<名前> に替えて出す
#   LC_ALL=C awk -v names="<名前> <名前>…" -v mode=report  -f skill-refs.awk <file>   見つけた所を「<行>: pjp-<名前>」で出す
#
# names は plugin に入る skill の名前 (pjp- を外したもの) を空白で区切って並べる。pjp-<名前> を名前として数えるのは、
# 前後が名前やパスの続きでないときだけ:
#
#   - 前の 1 字が英数字・_・.・/・\・- でない (行の頭も)。skills/pjp-drawio/ のようなパス (Windows の
#     %LOCALAPPDATA%\pjp-drawio\ も) と foo-pjp-drawio は替えない
#   - 後ろの 1 字が英数字・_・/・\・- でなく、「. と英数字」でもない (行の終わりも)。pjp-drawio-export・pjp-drawio/・
#     pjp-drawio\・pjp-drawio.md は替えない。文の終わりの . は名前の後ろとして数える
#
# \ は awk の正規表現の [] の中での読み方が実装で違うので、字で比べる。
#   - 名前が重なるとき (pjp-d3 と pjp-d3js) は長い方を取る
#
# LC_ALL=C で流す (1 バイトずつ比べる。UTF-8 の日本語の字は、どのバイトも上の字に当たらないので区切りになる)。

BEGIN {
  n_names = split(names, name_list, " ")
}

function is_word_or_path(c) {
  return c ~ /^[A-Za-z0-9_.\/-]$/ || c == "\\"
}

function ends_name(rest, len,    c, c2) {
  c = substr(rest, len + 1, 1)
  c2 = substr(rest, len + 2, 1)
  if (c ~ /^[A-Za-z0-9_\/-]$/ || c == "\\") return 0
  if (c == "." && c2 ~ /^[A-Za-z0-9]$/) return 0
  return 1
}

{
  line = $0
  done_part = ""
  prev = ""
  while ((p = index(line, "pjp-")) > 0) {
    before = (p > 1) ? substr(line, p - 1, 1) : prev
    rest = substr(line, p + 4)
    best = ""
    for (i = 1; i <= n_names; i++) {
      nm = name_list[i]
      if (substr(rest, 1, length(nm)) == nm && length(nm) > length(best) && ends_name(rest, length(nm))) {
        best = nm
      }
    }
    if (best != "" && !is_word_or_path(before)) {
      if (mode == "report") {
        printf "%d: pjp-%s\n", NR, best
        done_part = done_part substr(line, 1, p + 3 + length(best))
      } else {
        done_part = done_part substr(line, 1, p - 1) "pjp:" best
      }
      line = substr(rest, length(best) + 1)
    } else {
      done_part = done_part substr(line, 1, p + 3)
      line = rest
    }
    prev = substr(done_part, length(done_part), 1)
  }
  if (mode != "report") print done_part line
}
