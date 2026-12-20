# 印と、片方だけの変更の検査 (手順 6)

印は、生成も両方を読む test もできない、grep で見えない結合だけに付ける (機械で守る手のうち最後のもの)。付けすぎると、変えるたびに
相手を触る手間だけが増える。

## 形

```text
// <name>.LINT.IfChange(<塊の名前>)
… ほかの所と揃えて変える行 …
// <name>.LINT.ThenChange(<repo の root からのパス>:<塊の名前>, …)
```

md・html では `<!-- <name>.LINT.IfChange(<塊の名前>) -->` のように書く。

- `<name>`: 印の頭の名前。`cmd/check_ifchange/main.go` の `Name` で決め、空なら skill のディレクトリの名前 (`<skill>`)。repo の中で決めるのは
  この 1 か所で、文書には書き写さない (書くなら「`Name` の値」と指す)
- 数えるのは `<name>` の付いた印だけ。ほかの名前の印と、頭の名前の無い `LINT.IfChange` (取り込んだ他所のコードなど) は見ない
- 書く所: 行の頭のコメントに、印だけを書く。読むコメントの形は `cmd/check_ifchange/main.go` の `CommentStyles`
  (`//`・`#`・`--`・`;`・`/* … */`・`<!-- … -->`)。その repo の言語に合わせて足し引きする。md・html も読む先に入る
- 塊の名前: 必ず付ける。空白・括弧・`,`・`:` を含まない字で書く (日本語でもよい)。1 つのファイルの中で重ねない
- ThenChange の相手: repo の root からの相対パス (`/` で区切る) と塊の名前を `:` でつなぎ、`,` で並べる。在る塊を指し、自分を指さない
- 組の塊は互いを指す: A が B を指したら、B の ThenChange にも A を書く (検査が確かめるのは、この 2 つずつの指し返し)。どちらを
  変えても、もう片方を見させるため。1 つの塊の相手は何個でもよい。3 つ以上で揃えるときも、どれを変えてもほかの全部を見させたいなら、
  全部の組を書く (A↔B・B↔C だけでは、A を変えたときに C を求めない)
- 塊は入れ子にしない
- md の表や見出しの隣に置いてよい (GitHub の表示では、印のコメントの行で表が終わる)。読みやすさのため、前後に空行を置く

## 印を置かない所

- repo の外へ写るファイル: 配る skill の文書 (plugin・dotfiles などで配る `SKILL.md`・`references/`)・ほかの repo へ写す雛形。
  印の行が、配った先で agent や人の読む文に混ざり、雛形の印は写した先の repo に残る。そこの結合は、写らない所 (skill の
  `tests/` など) で両方を読む test で守る
- 生成物: 印は生成の源の側に置く (生成物は源から作り直すので、印が消える)

## 文書と例の書き方

決まりを説明する文書・skill・AGENTS.md・コメントの例では、頭の名前を `<name>` の置き字のまま書く。検査は、本当の名前の後ろに
`.LINT.` が続く所を全部印として読み、行の頭のコメントの印の形でなければ落とす (行の途中に書いた印が黙って効かない、を防ぐ)。

## 検査 (`check_ifchange`)

```sh
go -C <skills>/<skill>/scripts tool check_ifchange                     # 印の書き方 (作業ツリー。追っていない新しいファイルも)
go -C <skills>/<skill>/scripts tool check_ifchange --list              # 塊と相手を並べる
go -C <skills>/<skill>/scripts tool check_ifchange --base origin/main  # それに加えて、分かれ目から HEAD までの片方だけの変更
```

- 落とすもの: 塊の名前が無い・ThenChange で閉じていない・対の無い ThenChange・入れ子・名前の重なり・相手のファイルや塊が無い・
  相手が指し返さない・自分を指す・相手の形の誤り・印の形でない所にある `<name>.LINT.` (ほかの名前の一部 (`x-<name>.LINT.`・
  `x.<name>.LINT.`) は数えず、コメントの開きに空白なしで続くもの (`<!--<name>.LINT.`・`--<name>.LINT.`) は印として読む)
- 片方だけの変更 (`--base`): 分かれ目と HEAD で同じ名前の塊の中身を字で比べ、塊の中 (印の行を除く) が変わったのに、ThenChange の
  相手の塊 (印の行を含む) が変わっていないものを落とす。diff の設定 (hunk のつなぎ方・textconv) には左右されない
  - 印の行だけの変更 (印を足す・相手を足す・名前を直す・印の行を動かして塊を広げる狭める)・塊をファイルの中で動かしただけ、は
    中を変えたと数えない
  - 相手の塊を消したもの、ファイルを動かして相手のパスを直したものは通る (塊を消すと相手の ThenChange が宙に浮くので、相手の印を
    直すことになり、それを変えたものと数える)
  - 新しく足した塊は、中身が前のファイルに無ければ中身を足したことになるので、相手にも何か (相手の ThenChange に自分を足すなど) を変える
- `--base` には、毎回 ref を字で書く (手元は `origin/main`、CI は下の「CI」)。空の値は誤り (終了コード 2) にする。shell の変数で
  渡して空のまま流れると、何も比べずに通ってしまうため
- 逃がす: 片方だけでよいわけがあれば、分かれ目から HEAD までのどれかの commit の message に、行の頭から `NO_IFTTT=<わけ>` と書く
  (行の途中のものは数えない)。片方だけの変更の検査を飛ばし、飛ばしたものとわけを出す
- 読まないもの: 中身に NUL を含むファイル (binary)。`-diff` の属性を付けた字のファイルは読む
- 終了コード: 0 通る・1 直すところがある・2 使い方の誤り・git やファイルを読めない。純 Go (標準ライブラリのみ) と git で動く

## CI

PR で `--base` に base の branch (`origin/<base>`) を付けて流す。分かれ目 (merge-base) と、その後ろの commit の message
(`NO_IFTTT`) を読むので、履歴を取る (GitHub Actions なら `fetch-depth: 0`。全部の branch を `origin/<名前>` に取る)。

```yaml
  ifchange:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@<その repo の決まりの版>
        with:
          fetch-depth: 0
          persist-credentials: false
      - name: 印の書き方と、片方だけの変更
        env:
          # PR では base の branch との分かれ目から比べる (push・workflow_dispatch では空)
          BASE_REF: ${{ github.event_name == 'pull_request' && format('origin/{0}', github.base_ref) || '' }}
        run: |
          if [ -n "${BASE_REF}" ]; then
            go -C <skills>/<skill>/scripts tool check_ifchange --base "${BASE_REF}"
          elif [ "${GITHUB_EVENT_NAME}" = pull_request ]; then
            echo "PR なのに BASE_REF が空です" >&2
            exit 1
          else
            go -C <skills>/<skill>/scripts tool check_ifchange
          fi
```

- 比べる起点に `github.event.pull_request.base.sha` を使わない。PR を開いた (base を替えた) ときの base のまま動かないことがあり、
  `actions/checkout` が PR で取り出す merge の commit (`refs/pull/<番号>/merge`) は今の base の先端から作り直されるので、その後に
  base に入った変更 (その commit の message の `NO_IFTTT` も) までこの PR の変更に数える。base の側で片方の塊だけが変わっていれば、
  関係の無い PR が落ちるか検査ごと飛び、この PR が相手の塊だけを直したときは、base の側の変更と合わせて通ってしまう
- `origin/<base>` との分かれ目は、取り出したのが merge の commit なら、その merge を作ったときの base の先端 (`HEAD^1`) になり、
  PR の head (checkout に `ref:` を足したときなど) なら、PR が枝分かれした所になる。どちらでも PR の変更だけを比べる (`HEAD^1` を
  決め打ちすると、HEAD が merge の commit でないときに最後の commit しか比べない)
- `${{ … }}` は `run:` に直に埋めず、`env:` で渡す。push の run (`BASE_REF` が空) では、書き方の検査だけを流す。PR なのに空なら
  (env の名前を変えた・消した) 落とす。黙って書き方の検査だけになると、片方だけの変更を見ずに通る
- `pull_request_target`・`merge_group` で流すなら、条件にその event も足す (`github.base_ref` は `pull_request_target` でも入る。
  `merge_group` では `github.event.merge_group.base_ref` (`refs/heads/<名前>`) を使う)
- action の固定の仕方 (commit の SHA など)・runner・道具の用意 (devShell の中で流すなど) は、その repo の決まりに合わせる
- review の skill の「機械で確かめる」にも同じ検査 (`--base origin/main` のように ref を字で書く) を入れ、PR を出す前に手元で落とす

## 今ある印を移す

頭の名前の無い `LINT.IfChange` / `LINT.ThenChange(//a/b.cc)` (Google の形) や、ほかの形の印が既にある repo では:

1. `rg -n 'LINT\.(IfChange|ThenChange)'` で並べ、今の検査の script と CI を見つける
2. 塊ごとに名前を付けて移す: `LINT.IfChange` → `<name>.LINT.IfChange(<塊の名前>)`、`LINT.ThenChange(//a/b.cc)` →
   `<name>.LINT.ThenChange(a/b.cc:<相手の塊の名前>)`。Google の形はファイルを丸ごと指せるが、ここでは相手のファイルにも塊を作り、
   互いを指させる (片方向だった組は、両方向になる)
3. 前の検査を `check_ifchange` に替える (2 つ並べない)
4. `go -C <skills>/<skill>/scripts tool check_ifchange --list` で、全部の塊が対になったことを見る。移しただけの PR は印の行だけの変更なので、`--base` も通る
   (相手のファイルに新しく作った塊は、中身が前からあった行なら、中を足したことにならない)
