// 構成図 JSON を pJPD のデスクトップアプリで開き、窓の「agent に送る」を、打った agent の端末 (herdr・Orca) に結ぶ CLI (Windows だけ)。
// 待たずに戻る。アプリで開けないときは、ブラウザも開かず、わけと、返答に書くもの
// (JSON のパスと、ユーザーが打つ tool open のコマンド) を出して終了コード 3 で終わる。
//
//	go -C <skill>/scripts tool launch [--app <pjpd-app.exe>] [--skip-version-check] [--new-window] <図>.pjpd.json
//
// 窓が送る文は、このプログラムの写しが `send` を頭に付けて起こされて受け取る (internal/launch/bridge.go)。
package main

import (
	"os"

	"pjp-diagram-pjpd/scripts/internal/launch"
)

func main() {
	os.Exit(launch.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, launch.DefaultDeps()))
}
