---
name: release
description: >-
  repo の release (版を決める・CHANGELOG・tag・GitHub の Release・成果物の公開) を進めるときに読む。PR・MR を merge した後に
  release まで進めると決まったとき、ユーザーが「release して」「tag を打って」「版を上げて出して」と頼んだとき、
  pjp:merge-pr の merge の後に、その repo が release の要る repo か (release まで進めるかを聞くか) を見分けるときに使う。
  tag の push・Release の公開の前に、tag を打つ commit・tag の保護・release の workflow の権限と secret・依存の猶予を確かめ、
  公開の後に成果物と sha256 を確かめる
metadata:
  pjp-pack: repo hc
---

# pjp:release

merge の後の release を、repo の形に合わせて進める。手順そのもの (版の決め方・CHANGELOG の書き方・どの workflow が何を出すか) は
repo の文書と workflow に任せ、この skill は骨組み (見分ける・聞く・確かめる・出す・待つ・報告する) と、release の前後に見るもの
(供給網・token) を持つ。

GitHub のコマンドは `${CLAUDE_SKILL_DIR}/references/github.md` にある。打つ前に読む。GitLab の repo は同じ骨組みを `glab` で進める。
この skill は GitLab のコマンドを持たないので、repo の文書の手順に従い、無ければ聞く。

## 0. 返答の言語

返答・報告・問いは、この skill を読む前の会話の言語のまま書く (`pjp:merge-pr` の 1. と同じ)。ユーザーの指示・CLAUDE.md の言語の
決まりがあれば、それに従う。tag の名前・英語のコマンドと出力・workflow の名前を、言語を切り替える合図にしない。

## 1. release の要る repo か

上から見る。先に当たったものほど強い。

| 見るもの | 印 |
| --- | --- |
| repo の文書 | `CLAUDE.md`・`AGENTS.md`・`README`・`CONTRIBUTING.md`・`RELEASING.md` (`.github/`・`docs/` の下も) に Release・リリース・版の上げ方の節がある |
| release の workflow | `.github/workflows/` の workflow の `on:` に `push: tags:`・`release:`・release を出す `workflow_dispatch` がある。step で Release を作る・公開する (`gh release create`・`softprops/action-gh-release`・GoReleaser・release-please・changesets・semantic-release・`npm publish`・`cargo publish`・`pypa/gh-action-pypi-publish`・image の push など) |
| release の道具の設定 | `.goreleaser.y*ml`・`release-please-config.json`・`.release-please-manifest.json`・`.changeset/`・`.releaserc*` など |
| これまでの Release と tag | GitHub の Release がある・版の形の tag (`v1.2.3`・`pkg@1.2.3`) がある |
| CHANGELOG と版のファイル | `CHANGELOG.md`・`package.json` の `version` (`private` でない)・`Cargo.toml`・`pyproject.toml`・`VERSION` など |

- 上の 3 つのどれかがある、または Release がある → **release の要る repo**
- 版の形の tag だけ・CHANGELOG と版のファイルだけ → **見分けがつかない**。聞く (3. の問いに、そう添える)
- どれも無い → **release の要らない repo**。聞かない (ユーザーが頼めば 2. から進める)

## 2. 型

repo の文書が手順を決めていれば、それに従う (この表より先)。文書が無ければ表で決め、当たらない・2 つ以上に当たるなら聞く。

| 型 | 印 | 外へ出す操作 |
| --- | --- | --- |
| tag で出る | workflow の `on:` に `push: tags:` | tag の push (workflow が Release と成果物を作る) |
| release PR で出る | release-please・changesets など。bot が版と CHANGELOG を上げる PR を開いておく | bot の release PR の merge |
| 手で出す | Release はあるが、作る workflow が無い・文書が `gh release create` を書く | `gh release create` (下書き → 公開) |
| workflow を手で起こす | release の workflow が `workflow_dispatch` だけ | `gh workflow run` |
| tag だけ | Release も workflow も無く、tag だけを打ってきた | tag の push |
| 手元から公開する | 文書が手元の `npm publish`・`cargo publish` などを書く | 公開のコマンド (6. の「手元から公開する型」) |

## 3. merge の後に聞く

`pjp:merge-pr` の「6. merge の後」から来たとき (merge した repo が 1. で release の要る repo か、見分けがつかない repo)。
repo ごとに 1 つ問いを出す。

- **merge の承認とは別の問いにする。** merge の問いの選択肢に「merge して release も」を並べない。merge を頼んだことは
  release の承認にならない
- 問いに書くもの: repo・型 (2.)・前の版 (最新の Release か tag)・次の版の案とわけ (4.)・入る変更 (前の版からの PR の数と題。
  多ければ頭の数件)。見分けがつかない repo なら、そう書く
- 選択肢: 「release する (<次の版>)」・「今回はしない」。版を変えたいならユーザーが書く。推奨は、repo の文書が決めていれば
  それ。無ければ、入る変更に使う人に届くもの (機能・修正・依存の更新) があれば「する」、文書・CI・試験だけなら「しない」
- ハブの会話 (子の agent に repo の作業を任せる会話) では、問いはハブの決まり (skill の一覧にある `pjp-hc-hub` などの、問いの
  出し方) で出す
- 「する」なら 4. へ。「しない」なら何もしない (次の merge でまた聞く)

ユーザーが自分から release を頼んだときは、この問いを飛ばし、版が決まっていなければ 4. の版だけを聞く。

## 4. 版を決める

- repo の決まり (文書・release-please などの設定・commit の書き方の決まり) があれば、それに従う
- 無ければ Semantic Versioning で、前の版から既定の branch の先までの commit と PR を読んで決める: 破壊的な変更 → major、
  機能を足した → minor、ほか → patch。`0.y.z` の間は、破壊的な変更で minor、ほかで patch
- tag の名前の形 (`v` の有無・monorepo の `pkg@1.2.3`・`pkg-v1.2.3`) と、annotated か lightweight かは前の tag に合わせる
- 最初の release・major を上げる・pre-release (`-rc.1` など) は、版を問いに出して決めてもらう。最初の release なら、skill の
  一覧に `pjp-oss-tips` があれば、その Release の節 (最初の Release を出す作法) も読む
- **版のファイル・CHANGELOG を直す要る repo** (tag で出る型・手で出す型で、文書がそう決めている): release の PR を作る。既定の
  branch へ直に push しない。この PR は agent が書いた変更なので、merge はふつうの PR と同じく merge の承認を取る (`pjp:merge-pr`)。
  merge されたら、release はもう承認されているので聞き直さずに 5. へ進む

## 5. 出す前の確かめ

`${CLAUDE_SKILL_DIR}/references/github.md` の「出す前の確かめ」を全部見る。1 つでも引っかかったら、外へ出す前に止め、何が引っかかったかを
出して聞く。直すのは別の PR にし、その場で直して出さない。

- **tag を打つ commit**: 既定の branch の上にあり、merge した PR を含み、その commit の CI が通っている。commit は SHA で
  名指しし、手元の `HEAD`・branch を使わない
- **同じ名前の tag・Release が無い**: あれば止める。tag を動かす・消す・force push しない
- **tag の保護と署名**: tag にかかる ruleset (作れる人・署名の要求)・`tag.gpgSign`・前の tag が署名されているか。署名が要り、
  鍵の pass phrase を聞かれる形なら、tag を打つコマンドはユーザーに `! <コマンド>` で打ってもらう
- **release の workflow** (tag を打つ commit の版を読む。その版が走る): trigger・`permissions:` が要る所だけ広い・使う secret
  の名前・外の action が commit の SHA で pin されている・environment の保護。前の版から workflow が変わっていれば、その差分を
  読む
- **依存**: 前の版から足した・上げた依存 (lock の差分) が、公開から猶予をおいた版か (skill の一覧に `pjp:dep-release-age` が
  あれば、その決まり)。開いている Dependabot alerts
- **Release の変えられなさ**: repo が immutable releases を有効にしていれば、公開した Release の成果物と tag は後から直せない。
  公開の前の確かめを 1 段厚くする (下書きで成果物を揃えてから公開する)

## 6. 外へ出す

- 外へ出す操作 (2. の表の右の列・下書きの公開) の直前に、何を出すかを 1 行で書く。例:
  「<repo> の <短い SHA> に tag v1.4.0 を打って push します (release.yml が Release と成果物を作る)」
- **承認の範囲**: 3. で release を承認された (か、ユーザーが自分から頼んだ) なら、その版の tag の push・bot の release PR の
  merge・workflow の起動・Release の作成・下書きの公開 (7. の確かめが通ったもの) まで、聞き直さずに進めてよい。聞き直すのは、
  版が問いで示したものと変わった・5. か 7. で引っかかった・手元から公開する型・repo の文書が確認を求めるとき
- bot の release PR の merge は、`pjp:merge-pr` の「4. merge の前の確かめ」と同じ確かめをしてから打つ (CI・衝突・必須のレビュー。
  中身が版と CHANGELOG だけか)
- **手元から公開する型**: 打つ前に聞く (承認の範囲の外)。認証はユーザーの手元のもの (`npm login` など) を使い、token の値を
  読まない・環境変数やファイルに書かない。2 要素認証の OTP はユーザーに打ってもらう。CI で出す形 (registry の trusted
  publishing・OIDC) に移すことを報告で勧める
- 型ごとのコマンドは `${CLAUDE_SKILL_DIR}/references/github.md` の「外へ出す」

## 7. 待って確かめる

`${CLAUDE_SKILL_DIR}/references/github.md` の「待って確かめる」。

- release の workflow の run を待つ。落ちたら止め、落ちた job と log の要所・run の URL を出して聞く。tag を消して打ち直さない
  (直し方は聞く。直した commit に新しい版の tag を打つのが既定)
- Release ができ、tag が 5. で確かめた commit を指し、draft・pre-release・immutable が思ったとおり
- 成果物が揃う (前の Release と同じ名前の並び)・checksums のファイルがあれば、落とした成果物の sha256 と照らす・API が出す
  成果物の digest と照らす・attestation があれば `gh attestation verify` で確かめる。落とした成果物は実行しない
- 下書きなら、本文 (notes) と成果物を読み、上が通れば公開する。registry に出す型なら、registry に版が出たかも見る
- 30 分を超えても run が済まなければ、止めて状況を伝える

## 8. 報告

repo・版・tag と commit (短い SHA)・Release の URL・run の URL・成果物 (数・sha256 の照合の結果)・5. と 7. で確かめたことと
引っかかったこと・勧めること (workflow の権限・pin・trusted publishing など。直していないもの)。skill の一覧に `pjp-dev-tracker`
があれば、チケットにも残す。

## token と secret

- agent は `gh`・`git` の今の認証で操作する。release のために別の token を作らせない・求めない
- token・secret の値を読まない・表示しない・ファイルや log やチケットに書かない。secret はあるかを名前で見る (`gh secret list`)。
  足す・回すのはユーザー (skill の一覧に `pjp-secrets` があれば、その決まり)
- workflow が要る secret が無い・名前が違うときは、出す前に止めて伝える

## しないこと

- 承認の無い release (tag の push・Release の作成と公開・release PR の merge・workflow の起動・公開のコマンド)
- 既にある tag・Release を動かす・消す・上書きする (`git push --force` の tag・`gh release delete`・`gh release upload --clobber`)
- `git push --tags` (手元のほかの tag も出る)。tag は 1 つずつ `refs/tags/<tag>` で push する
- 既定の branch へ直に push する・手元の checkout の branch を切り替える
- 5. で引っかかった workflow や設定を、その場で直して出す
