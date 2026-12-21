// Chrome の localStorage (leveldb の .log) から、構成図エディタが保存した図を取り出す (控えの手)。
//
// ユーザーに「変更点を出す」「JSON を出す」を貼ってもらえないときだけ使う。Chrome が書いている最中のファイルを
// 直に読まないよう、leveldb のディレクトリを一時ディレクトリへ写してから読む。
package recover

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf16"
)

// BlockSize は LevelDB log の物理ブロック長 (32KB)。
const BlockSize = 32768

// Prefixes は新旧エディタが localStorage に保存するキーのプレフィックス (優先順)。
var Prefixes = []string{"pjpd:", "arch-diagram-editor:", "pjp-arch-editor:"}

var ignoredSuffixes = []string{"lang", "theme", "toolbar"}

// KV は WriteBatch 内の Put エントリのキーと値。
type KV struct {
	Key   []byte
	Value []byte
}

// ScanResult は図キーの初出順と最後に書かれた JSON 文字列を保持する。
type ScanResult struct {
	Order  []string
	Values map[string]string
}

// IsDiagramKey はエディタの図の状態キー (`pjpd:<id>`・`arch-diagram-editor:<id>`・`pjp-arch-editor:<id>`) か判定する。
func IsDiagramKey(name string) bool {
	matchedPrefix := ""
	for _, p := range Prefixes {
		if strings.HasPrefix(name, p) {
			matchedPrefix = p
			break
		}
	}
	if matchedPrefix == "" {
		return false
	}
	rest := name[len(matchedPrefix):]
	for _, ign := range ignoredSuffixes {
		if rest == ign {
			return false
		}
	}
	return !strings.HasSuffix(name, ":view")
}

// ResolveKey は `--key` の指定から `found` 内のキー名を解決する。
// プレフィックス付きなら完全一致のみ、プレフィックス無し (`<id>` のみ) なら新→旧プレフィックスの順で探す。
func ResolveKey(rawKey string, found map[string]string) (string, bool) {
	for _, p := range Prefixes {
		if strings.HasPrefix(rawKey, p) {
			_, ok := found[rawKey]
			if !ok {
				return "", false
			}
			return rawKey, true
		}
	}
	for _, p := range Prefixes {
		cand := p + rawKey
		if _, ok := found[cand]; ok {
			return cand, true
		}
	}
	return "", false
}

// LogRecords は LevelDB の log の物理レコード (32KB block・7 バイトの頭) をつなぎ、論理レコード (WriteBatch) を返す。
func LogRecords(data []byte) [][]byte {
	var records [][]byte
	var buf []byte
	pos := 0
	for pos+7 <= len(data) {
		left := BlockSize - (pos % BlockSize)
		if left < 7 {
			pos += left
			continue
		}
		length := int(binary.LittleEndian.Uint16(data[pos+4 : pos+6]))
		kind := data[pos+6]
		end := pos + 7 + length
		if end > len(data) {
			end = len(data)
		}
		body := data[pos+7 : end]
		pos += 7 + length
		if kind == 0 && length == 0 {
			continue
		}
		switch kind {
		case 1: // FULL
			rec := append([]byte(nil), body...)
			records = append(records, rec)
			buf = nil
		case 2: // FIRST
			buf = append([]byte(nil), body...)
		case 3: // MIDDLE
			buf = append(buf, body...)
		case 4: // LAST
			rec := make([]byte, 0, len(buf)+len(body))
			rec = append(rec, buf...)
			rec = append(rec, body...)
			records = append(records, rec)
			buf = nil
		}
	}
	return records
}

func readVarint(b []byte, i int) (int, int, bool) {
	var val uint64
	var shift uint
	for {
		if i >= len(b) || shift >= 64 {
			return 0, i, false
		}
		c := b[i]
		i++
		val |= uint64(c&0x7F) << shift
		if c&0x80 == 0 {
			if val > uint64(len(b)) {
				return 0, i, false
			}
			return int(val), i, true
		}
		shift += 7
	}
}

// BatchPuts は WriteBatch (seq 8・count 4・[tag key value]…) の put を返す。
func BatchPuts(rec []byte) []KV {
	if len(rec) < 12 {
		return nil
	}
	count := binary.LittleEndian.Uint32(rec[8:12])
	var puts []KV
	i := 12
	for range count {
		if i >= len(rec) {
			return puts
		}
		tag := rec[i]
		i++
		klen, nextI, ok := readVarint(rec, i)
		if !ok || nextI+klen > len(rec) {
			return puts
		}
		key := rec[nextI : nextI+klen]
		i = nextI + klen
		switch tag {
		case 1:
			vlen, nextI2, ok := readVarint(rec, i)
			if !ok || nextI2+vlen > len(rec) {
				return puts
			}
			val := rec[nextI2 : nextI2+vlen]
			i = nextI2 + vlen
			puts = append(puts, KV{Key: key, Value: val})
		case 0:
			// Delete record: skip
		default:
			return puts
		}
	}
	return puts
}

// Decode は Chrome の localStorage の文字列 (頭 1 バイトが 0 なら UTF-16LE、1 なら Latin-1) を復号する。
func Decode(b []byte) (string, bool) {
	if len(b) == 0 {
		return "", false
	}
	switch b[0] {
	case 0:
		payload := b[1:]
		nPairs := len(payload) / 2
		u16 := make([]uint16, nPairs)
		for i := range nPairs {
			u16[i] = binary.LittleEndian.Uint16(payload[i*2 : i*2+2])
		}
		runes := utf16.Decode(u16)
		if len(payload)%2 != 0 {
			runes = append(runes, '\uFFFD')
		}
		return string(runes), true
	case 1:
		payload := b[1:]
		runes := make([]rune, len(payload))
		for i, c := range payload {
			runes[i] = rune(c)
		}
		return string(runes), true
	default:
		return "", false
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// Scan は leveldb ディレクトリ内の `*.log` を一時ディレクトリへ写して走査し、図キーごとに最後に書かれた値を返す。
func Scan(leveldbDir string) (ScanResult, error) {
	res := ScanResult{
		Values: make(map[string]string),
	}
	tmp, err := os.MkdirTemp("", "pjpd-leveldb-*")
	if err != nil {
		return res, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	entries, err := os.ReadDir(leveldbDir)
	if err != nil {
		return res, err
	}
	var logNames []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".log") {
			logNames = append(logNames, entry.Name())
		}
	}
	sort.Strings(logNames)

	for _, name := range logNames {
		src := filepath.Join(leveldbDir, name)
		dst := filepath.Join(tmp, name)
		if err := copyFile(src, dst); err != nil {
			return res, err
		}
		data, err := os.ReadFile(dst)
		if err != nil {
			return res, err
		}
		for _, rec := range LogRecords(data) {
			for _, kv := range BatchPuts(rec) {
				if len(kv.Key) == 0 || kv.Key[0] != '_' {
					continue
				}
				sep := bytes.IndexByte(kv.Key, 0)
				if sep < 0 {
					continue
				}
				keyName, ok := Decode(kv.Key[sep+1:])
				if !ok || keyName == "" || !IsDiagramKey(keyName) {
					continue
				}
				text, ok := Decode(kv.Value)
				if !ok {
					continue
				}
				if _, exists := res.Values[keyName]; !exists {
					res.Order = append(res.Order, keyName)
				}
				res.Values[keyName] = text
			}
		}
	}
	return res, nil
}

// ---- Ordered JSON parsing & 1-space formatting (Python json.dumps(..., ensure_ascii=False, indent=1) 互換)

type orderedMember struct {
	Key   string
	Value any
}

type orderedObject struct {
	Members []orderedMember
	Index   map[string]int
}

func parseOrderedValue(dec *json.Decoder, firstTok json.Token) (any, error) {
	delim, isDelim := firstTok.(json.Delim)
	if !isDelim {
		return firstTok, nil
	}
	switch delim {
	case '{':
		obj := &orderedObject{Index: make(map[string]int)}
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return nil, err
			}
			key, ok := kt.(string)
			if !ok {
				return nil, fmt.Errorf("expected string key, got %T", kt)
			}
			vt, err := dec.Token()
			if err != nil {
				return nil, err
			}
			val, err := parseOrderedValue(dec, vt)
			if err != nil {
				return nil, err
			}
			if idx, exists := obj.Index[key]; exists {
				obj.Members[idx].Value = val
			} else {
				obj.Index[key] = len(obj.Members)
				obj.Members = append(obj.Members, orderedMember{Key: key, Value: val})
			}
		}
		if _, err := dec.Token(); err != nil { // closing '}'
			return nil, err
		}
		return obj, nil
	case '[':
		arr := make([]any, 0)
		for dec.More() {
			vt, err := dec.Token()
			if err != nil {
				return nil, err
			}
			val, err := parseOrderedValue(dec, vt)
			if err != nil {
				return nil, err
			}
			arr = append(arr, val)
		}
		if _, err := dec.Token(); err != nil { // closing ']'
			return nil, err
		}
		return arr, nil
	default:
		return nil, fmt.Errorf("unexpected delimiter %v", delim)
	}
}

func marshalScalarUTF8(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

func writeIndentedJSON(buf *bytes.Buffer, v any, depth int) error {
	switch val := v.(type) {
	case *orderedObject:
		if len(val.Members) == 0 {
			buf.WriteString("{}")
			return nil
		}
		buf.WriteString("{\n")
		childIndent := strings.Repeat(" ", depth+1)
		for i, m := range val.Members {
			if i > 0 {
				buf.WriteString(",\n")
			}
			keyStr, err := marshalScalarUTF8(m.Key)
			if err != nil {
				return err
			}
			buf.WriteString(childIndent)
			buf.WriteString(keyStr)
			buf.WriteString(": ")
			if err := writeIndentedJSON(buf, m.Value, depth+1); err != nil {
				return err
			}
		}
		buf.WriteByte('\n')
		buf.WriteString(strings.Repeat(" ", depth))
		buf.WriteByte('}')
		return nil
	case []any:
		if len(val) == 0 {
			buf.WriteString("[]")
			return nil
		}
		buf.WriteString("[\n")
		childIndent := strings.Repeat(" ", depth+1)
		for i, elem := range val {
			if i > 0 {
				buf.WriteString(",\n")
			}
			buf.WriteString(childIndent)
			if err := writeIndentedJSON(buf, elem, depth+1); err != nil {
				return err
			}
		}
		buf.WriteByte('\n')
		buf.WriteString(strings.Repeat(" ", depth))
		buf.WriteByte(']')
		return nil
	default:
		s, err := marshalScalarUTF8(val)
		if err != nil {
			return err
		}
		buf.WriteString(s)
		return nil
	}
}

func parseOrderedJSON(text string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	root, err := parseOrderedValue(dec, tok)
	if err != nil {
		return nil, err
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, errors.New("extra data after JSON value")
		}
		return nil, err
	}
	return root, nil
}

func extractSavedField(text string) string {
	root, err := parseOrderedJSON(text)
	if err != nil {
		return "?"
	}
	obj, ok := root.(*orderedObject)
	if !ok {
		return "?"
	}
	idx, exists := obj.Index["saved"]
	if !exists {
		return "?"
	}
	val := obj.Members[idx].Value
	switch v := val.(type) {
	case string:
		return v
	case nil:
		return "None"
	default:
		return fmt.Sprint(v)
	}
}

func formatOutputJSON(text string, stateOnly bool) (string, error) {
	root, err := parseOrderedJSON(text)
	if err != nil {
		return "", err
	}
	if stateOnly {
		if obj, ok := root.(*orderedObject); ok {
			if idx, exists := obj.Index["state"]; exists {
				root = obj.Members[idx].Value
			}
		}
	}
	var buf bytes.Buffer
	if err := writeIndentedJSON(&buf, root, 0); err != nil {
		return "", err
	}
	return buf.String(), nil
}

const usageText = `使い方:
  go -C <skill>/scripts tool recover_from_chrome <leveldb のディレクトリ> [--key <id|pjpd:<id>|arch-diagram-editor:<id>|pjp-arch-editor:<id>>] [--list] [--state-only]
`

type cliOptions struct {
	leveldb   string
	key       string
	keyGiven  bool
	list      bool
	stateOnly bool
	help      bool
}

func parseArgs(args []string) (cliOptions, error) {
	var opts cliOptions
	var positionals []string
	endFlags := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !endFlags {
			switch {
			case a == "--":
				endFlags = true
				continue
			case a == "-h" || a == "--help":
				opts.help = true
				return opts, nil
			case a == "--list":
				opts.list = true
				continue
			case a == "--state-only":
				opts.stateOnly = true
				continue
			case a == "--key":
				if i+1 >= len(args) {
					return opts, errors.New("--key に値がありません")
				}
				i++
				opts.key = args[i]
				opts.keyGiven = true
				continue
			case strings.HasPrefix(a, "--key="):
				opts.key = a[len("--key="):]
				opts.keyGiven = true
				continue
			case strings.HasPrefix(a, "-"):
				return opts, fmt.Errorf("知らないオプションです: %s", a)
			}
		}
		positionals = append(positionals, a)
	}
	if len(positionals) == 0 {
		return opts, errors.New("leveldb のディレクトリのパスを渡してください")
	}
	if len(positionals) > 1 {
		return opts, fmt.Errorf("余分な引数です: %s", strings.Join(positionals[1:], " "))
	}
	opts.leveldb = positionals[0]
	return opts, nil
}

// Run は CLI のエントリポイントを実行し、終了コードを返す。
func Run(args []string, stdout, stderr io.Writer) int {
	opts, err := parseArgs(args)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "recover_from_chrome: %v\n%s", err, usageText)
		return 2
	}
	if opts.help {
		_, _ = fmt.Fprint(stdout, usageText)
		return 0
	}
	info, statErr := os.Stat(opts.leveldb)
	if statErr != nil || !info.IsDir() {
		_, _ = fmt.Fprintf(stderr, "leveldb のディレクトリがありません: %s\n", opts.leveldb)
		return 2
	}

	found, err := Scan(opts.leveldb)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "leveldb の読み取りに失敗しました: %v\n", err)
		return 1
	}

	if opts.list {
		for _, name := range found.Order {
			saved := extractSavedField(found.Values[name])
			_, _ = fmt.Fprintf(stdout, "%s\t%s\n", name, saved)
		}
		return 0
	}

	var targetKey string
	if opts.keyGiven {
		resolved, ok := ResolveKey(opts.key, found.Values)
		if !ok {
			hint := opts.key
			hasPrefix := false
			for _, p := range Prefixes {
				if strings.HasPrefix(opts.key, p) {
					hasPrefix = true
					break
				}
			}
			if !hasPrefix {
				parts := make([]string, len(Prefixes))
				for i, p := range Prefixes {
					parts[i] = p + opts.key
				}
				hint = strings.Join(parts, " / ")
			}
			_, _ = fmt.Fprintf(
				stderr,
				"%s は .log にありません (.ldb に移ったか、まだ書かれていない)。ユーザーに「JSON を出す」を貼ってもらう\n",
				hint,
			)
			return 1
		}
		targetKey = resolved
	} else if len(found.Order) == 1 {
		targetKey = found.Order[0]
	} else {
		shown := "(見つかりません)"
		if len(found.Order) > 0 {
			shown = strings.Join(found.Order, ", ")
		}
		_, _ = fmt.Fprintf(stderr, "キーを --key で選んでください: %s\n", shown)
		return 1
	}

	formatted, err := formatOutputJSON(found.Values[targetKey], opts.stateOnly)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "JSON の復元に失敗しました (%s): %v\n", targetKey, err)
		return 1
	}
	_, _ = fmt.Fprintln(stdout, formatted)
	return 0
}
