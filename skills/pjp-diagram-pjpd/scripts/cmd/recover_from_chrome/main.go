// Chrome の localStorage (leveldb の .log) から、構成図エディタが保存した図を取り出す CLI。
//
//	go -C <skill>/scripts tool recover_from_chrome <leveldb のディレクトリ> [--key <id>] [--list] [--state-only]
package main

import (
	"os"

	"pjp-diagram-pjpd/scripts/internal/recover"
)

func main() {
	os.Exit(recover.Run(os.Args[1:], os.Stdout, os.Stderr))
}
