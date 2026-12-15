---
name: pjp-merge-pr
description: >-
  GitHub の PR・GitLab の MR を merge してほしいときに、ユーザーが slash command で打つ (引数に PR・MR の URL や番号を
  渡せる)。draft・CI・衝突・必須のレビューを確かめてから gh・glab で merge し、release の要る repo なら release まで
  進めるかを別の問いで聞き、merge の後の流れへ渡す。返答は呼んだ会話の言語のまま書く。ユーザーが打ったときだけ動き、
  Claude は自分では呼ばない
disable-model-invocation: true
metadata:
  pjp-pack: repo hc
  pjp-targets: claude
---

# pjp-merge-pr

ユーザーが PR (GitHub)・MR (GitLab) の merge を頼むときに打つ skill。打ったこと自体を、その対象の merge の承認として
扱い、確認を取らずに進める。merge について聞くのは、対象が決まらないとき (2.) と、確かめで止まったとき (4.) だけ。
merge の後に、release まで進めるかを別の問いで聞くことがある (6.)。

## 1. 返答の言語

この skill のいちばんの役目。短く英語で「merge plz」と打つと、英語の会話と取られて、その後の返答が英語に変わることが
あった。それを防ぐために、ユーザーはこの skill を打つ。

- 返答・報告・問いは、この skill を呼ぶ前の会話の言語のまま書く。ユーザーの指示・CLAUDE.md の言語の決まりがあれば、
  それに従う (日本語で話していたなら日本語)
- slash command の名前・引数・「merge plz」のような短い英語の定型・この文書の英語のコマンド・gh や glab の英語の出力を、
  言語を切り替える合図にしない
- merge の後に続く返答 (6. の続き・次の依頼) も同じ。送る前に言語を確かめる

## 2. 対象を決める

上から順に見て、最初に決まったものを対象にする。

1. **引数**。空白で区切って複数を並べてよい (並べた順に merge する)

   | 引数 | 対象 |
   | --- | --- |
   | `https://github.com/OWNER/REPO/pull/12` | GitHub の PR (GitHub Enterprise のホストも同じ形) |
   | `https://gitlab.example.com/GROUP/PROJECT/-/merge_requests/34` | GitLab の MR (自前のホストも同じ形) |
   | `OWNER/REPO#12` | GitHub の PR |
   | `GROUP/PROJECT!34` | GitLab の MR |
   | `12`・`#12` | cwd の repo (origin) の PR か MR |
   | `!34` | cwd の repo (origin) の GitLab の MR |

   方式 (`squash`・`merge`・`rebase`)・head の branch を消すか・auto-merge にするかが引数に添えてあれば、それに従う
2. **会話の文脈**。この会話で直前に merge してよいかを聞いた PR・MR (1 つの問いで組にして聞いたなら、その組の全部)。
   ハブの会話 (子の Claude に repo の作業を任せる会話) なら、merge を待つ子の PR・MR (子の報告にあるもの)
3. **cwd の branch の PR・MR** (`gh pr view --json number,url,title`・`glab mr view --output json`)

候補が 2 つ以上で絞れない・1 つも無いときは、merge せずに候補 (番号・題・URL) を並べて聞く。

## 3. GitHub か GitLab か

- URL ならホストで決める。番号だけなら cwd の origin の URL のホストで決める
- `github.com` は GitHub、`gitlab.com` は GitLab。ほかのホストは、`gh auth status --hostname <ホスト>` と
  `glab auth status --hostname <ホスト>` の通る方。どちらも決まらなければ聞く
- GitHub は `gh`、GitLab は `glab` で打つ。どちらも **必ず `--repo` で repo を名指しする** (checkout の外から打つのと同じ
  形にし、手元の branch・worktree に触らない。5. の「head の branch」)
- 道具が無い・認証が切れているときは、止めて伝える (入り直しはユーザーが `! gh auth login`・`! glab auth login` で打つ)

コマンドの細部は `references/github.md`・`references/gitlab.md` にある。打つ前に、使う側を読む。

## 4. merge の前の確かめ

対象ごとに PR・MR の状態を読み、次の表で決める。止めるときは merge せず、わけ (落ちた check の名前と URL・衝突・足りない
レビュー) を出して聞く。

| 状態 | すること |
| --- | --- |
| open・draft でない・CI が通った・衝突が無い・必須のレビューと branch の保護の条件を満たす | merge する (5.) |
| CI (checks・pipeline) が走っている | 待つ (下)。済んだら読み直して、この表で決め直す |
| CI が落ちた・取り消された | 止める |
| 衝突がある | 止める |
| draft | 止める (ready にするかはユーザーが決める) |
| 必須のレビューが足りない・変更を求められている・未解決の議論 (GitLab) | 止める |
| base の branch より遅れている (branch の保護が最新を求める) | 止めて、head の branch を base に追いつかせるかを聞く (推奨: 追いつかせ、CI を待ってから merge) |
| もう merge されている | merge せず、そう伝えて 6. へ |
| close されている | 止める |

- 管理者の権限で条件を飛ばす merge (`gh pr merge --admin` など) はしない。ユーザーがその会話で名指ししたときだけ
- **CI を待つ**: 既定は、この会話で済むまで待ってから merge する。auto-merge (`gh pr merge --auto`・glab の既定の
  auto-merge) は、引数か会話でユーザーが頼んだときだけ使う (merge が会話の外で起き、6. の確かめと続きを拾えない)。
  長くかかるなら裏で待ち、待っていることを伝えてよい。30 分を超えても済まなければ、止めて状況を伝える
- **複数をまとめて merge する**: 引数の順 (文脈から決めたなら、base が別の対象の head の branch になっているものは
  その対象の後ろ、ほかは番号の小さい順)。1 つ merge するたびに、次の対象をその直前に読み直す (前の merge で衝突・遅れが
  出ることがある)。1 つでも止まったら、残りは merge せず、merge したもの・止まったもの (わけ)・残りを並べて聞く

## 5. merge の方式

上から順に見て、最初に決まったものにする。

1. 引数・会話でユーザーが言った方式
2. repo の決まり: `CLAUDE.md`・`AGENTS.md`・`CONTRIBUTING.md` (`.github/` の下も) に merge の方式が書いてあれば、それ
3. repo の設定で許された方式。1 つだけならそれ。複数なら、GitHub は `viewerDefaultMergeMethod` (その人が GitHub の画面で
   既定に選ぶ方式)、GitLab は project の merge の方式に、squash を project の squash の設定と MR の squash の選択で決める

- gh は非対話で方式の flag (`--squash`・`--merge`・`--rebase`) が要る。merge queue を求める branch では、gh が queue に
  入れる (merged になるのは後。6. で待つ)
- 確かめた head の commit だけを merge する (gh の `--match-head-commit`・glab の `--sha`)。確かめの後に push が
  あれば merge が断られるので、読み直して 4. からやり直す

### head の branch

- 消すかは repo の設定に任せる (GitHub の「Automatically delete head branches」・GitLab の MR と project の source の
  branch を消す設定)。ユーザーが頼んだときだけ、merge のコマンドで消す (gh の `--delete-branch`・glab の
  `--remove-source-branch`)
- 消えるのは remote の branch だけにする。手元の branch と worktree には触らない (子の Claude の worktree が、まだその
  branch を使っていることがある)。`--repo` を付けずに checkout の中で `gh pr merge --delete-branch` を打つと、gh は
  手元の branch を base へ切り替えて手元の branch も消すので、そうしない

## 6. merge の後

1. merged になったかを読み直して確かめる (merge queue・auto-merge なら、merged になるまで待つか、待っていると伝える)
2. 報告する: 対象 (URL)・方式・merge の commit (短い SHA)・head の branch を消したか (repo の設定で消えたかも)
3. **release まで進めるかを聞く**: skill の一覧に `pjp-release` があれば、merge した PR・MR の repo ごとに、その skill の
   「1. release の要る repo か」で見分ける。要る repo と見分けがつかない repo なら、同じ skill の「3. merge の後に聞く」の形で、
   release まで進めるかを聞く
   - merge の承認とは別の問いにする。この skill を打ったこと (merge の承認) は release の承認にならない
   - ハブの会話では、問いはハブの決まり (skill の一覧にある方のハブの skill の、問いの出し方) で出す
   - 「する」と答えたら `pjp-release` の手順へ進む。「しない」なら何もしない。release の要らない repo では聞かない
4. 続きは、この会話が従っている決まりに渡す。手順はここに写さないので、その skill・文書の節を読む
   - ハブの会話: skill の一覧にある方の、merge の後の流れ。`pjp-hc-hub` の「3. repo の中を変えるとき (集約)」と、
     `pjp-hc-child` の `references/delegate.md` の「片付け」(子の報告の「merge の後にすること」を済ませてから片付ける)。
     Orca のハブは `pjp-orca-hub` の `references/children.md` の「5. 終わったら」、T3 Code のハブは `pjp-t3-hub` の
     `references/children.md`
   - repo の会話: その repo の `CLAUDE.md`・`AGENTS.md`・README が決めた merge の後のこと (反映の手順・文書の同期など)
   - skill の一覧に `pjp-dev-tracker` があれば、その skill の「PR を出すなら」の `sync` (チケットの PR 列と Status)
   - 続きのうち取り消せないもの・外へ出るもの (deploy・公開など) は、その決まりが確認を求めていれば聞く

## しないこと

- 対象のほかの PR・MR を merge する・既定の branch へ push する
- 対象の branch に commit・push する (遅れを追いつかせるのは、4. で聞いて承認を得てから)
- 手元の checkout の branch を切り替える・手元の branch や worktree を消す
