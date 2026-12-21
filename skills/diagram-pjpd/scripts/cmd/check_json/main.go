// 構成図 JSON が UTF-8 (BOM 可) の単一 JSON として読めるかを確かめ、トップの editor の有無と steps の長さを返す。
//
// 純 Go (標準ライブラリのみ・CGO_ENABLED=0) で動く JSON 検査コマンド。
//
//	go -C <skill>/scripts tool check_json <図>.json
//
// 出力 (stdout): "<has_editor: 0|1> <n_steps: 0以上の整数>\n"
// 終了コード: 0 = 有効な JSON / 1 = 読めない・JSON として不正 / 2 = 引数の誤り
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"unicode/utf8"
)

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

func inspectJSON(raw []byte) (hasEditor bool, nSteps int, err error) {
	raw = bytes.TrimPrefix(raw, utf8BOM)
	if !utf8.Valid(raw) {
		return false, 0, errors.New("invalid UTF-8 encoding")
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return false, 0, errors.New("empty JSON input")
	}

	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	var top any
	if err := dec.Decode(&top); err != nil {
		return false, 0, err
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return false, 0, errors.New("extra data after top-level JSON value")
		}
		return false, 0, err
	}

	obj, ok := top.(map[string]any)
	if !ok {
		return false, 0, nil
	}
	_, hasEditor = obj["editor"]
	if stepsVal, exists := obj["steps"]; exists {
		if arr, isArr := stepsVal.([]any); isArr {
			nSteps = len(arr)
		}
	}
	return hasEditor, nSteps, nil
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || args[0] == "" || args[0] == "-h" || args[0] == "--help" {
		if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
			_, _ = fmt.Fprintln(stdout, "usage: check_json <diagram.json>")
			return 0
		}
		_, _ = fmt.Fprintln(stderr, "usage: check_json <diagram.json>")
		return 2
	}
	raw, err := os.ReadFile(args[0])
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	hasEditor, nSteps, err := inspectJSON(raw)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	ed := 0
	if hasEditor {
		ed = 1
	}
	_, _ = fmt.Fprintf(stdout, "%d %d\n", ed, nSteps)
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
