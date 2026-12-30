// 構成図 JSON を検証し、読み込んだ状態の公開エディタ (pJPD) を既定のブラウザで開く CLI。
// Linux・macOS・WSL・Windows (Bash / PowerShell) 共通の純 Go (CGO_ENABLED=0) 実装。
//
//	go -C <skill>/scripts tool open [--lang ja|en] [--step <N>] [--print] [--base-url <URL>] [--max-url <字数>] <図>.pjpd.json
package main

import (
	"os"

	"pjp-diagram-pjpd/scripts/internal/open"
)

func main() {
	os.Exit(open.Run(os.Args[1:], os.Stdout, os.Stderr, open.DefaultDeps()))
}
