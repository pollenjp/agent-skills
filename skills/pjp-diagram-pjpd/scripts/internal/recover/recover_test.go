// recover_from_chrome の単体テスト。leveldb の log を手で組み、Chrome の localStorage の形で読めるかを見る。
//
// 新プレフィックス `pjpd:` (GitHub Pages origin・file://) と旧プレフィックス `arch-diagram-editor:`・`pjp-arch-editor:` のすべてを検証する。
package recover_test

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"unicode/utf16"

	"pjp-diagram-pjpd/scripts/internal/recover"
)

func encodeVarint(n int) []byte {
	var out []byte
	v := uint64(n)
	for {
		b := byte(v & 0x7F)
		v >>= 7
		if v != 0 {
			out = append(out, b|0x80)
		} else {
			return append(out, b)
		}
	}
}

func encodeLatin1(s string) []byte {
	runes := []rune(s)
	out := make([]byte, len(runes))
	for i, r := range runes {
		out[i] = byte(r)
	}
	return out
}

func encodeUTF16LE(s string) []byte {
	u16 := utf16.Encode([]rune(s))
	out := make([]byte, len(u16)*2)
	for i, w := range u16 {
		binary.LittleEndian.PutUint16(out[i*2:i*2+2], w)
	}
	return out
}

func lsKey(name, origin string) []byte {
	if origin == "" {
		origin = "file://"
	}
	var b bytes.Buffer
	b.WriteByte('_')
	b.Write(encodeLatin1(origin))
	b.Write([]byte{0x00, 0x01})
	b.Write(encodeLatin1(name))
	return b.Bytes()
}

func lsVal(text string, useUTF16 bool) []byte {
	if useUTF16 {
		return append([]byte{0x00}, encodeUTF16LE(text)...)
	}
	return append([]byte{0x01}, encodeLatin1(text)...)
}

func buildBatch(seq uint64, puts []recover.KV) []byte {
	var body bytes.Buffer
	var hdr [12]byte
	binary.LittleEndian.PutUint64(hdr[0:8], seq)
	binary.LittleEndian.PutUint32(hdr[8:12], uint32(len(puts)))
	body.Write(hdr[:])
	for _, kv := range puts {
		body.WriteByte(0x01)
		body.Write(encodeVarint(len(kv.Key)))
		body.Write(kv.Key)
		body.Write(encodeVarint(len(kv.Value)))
		body.Write(kv.Value)
	}
	return body.Bytes()
}

// buildLogFile は論理レコードを、32KB の block をまたぐときは FIRST / MIDDLE / LAST に割って並べる (checksum は 0)。
func buildLogFile(records [][]byte) []byte {
	var out bytes.Buffer
	for _, rec := range records {
		rem := rec
		first := true
		for {
			left := recover.BlockSize - (out.Len() % recover.BlockSize)
			if left < 7 {
				out.Write(make([]byte, left))
				continue
			}
			room := left - 7
			var part []byte
			if len(rem) > room {
				part = rem[:room]
				rem = rem[room:]
			} else {
				part = rem
				rem = nil
			}
			var kind byte
			if first {
				if len(rem) == 0 {
					kind = 1 // FULL
				} else {
					kind = 2 // FIRST
				}
			} else {
				if len(rem) == 0 {
					kind = 4 // LAST
				} else {
					kind = 3 // MIDDLE
				}
			}
			var hdr [7]byte
			binary.LittleEndian.PutUint32(hdr[0:4], 0)
			binary.LittleEndian.PutUint16(hdr[4:6], uint16(len(part)))
			hdr[6] = kind
			out.Write(hdr[:])
			out.Write(part)
			first = false
			if len(rem) == 0 {
				break
			}
		}
	}
	return out.Bytes()
}

func scanBytes(t *testing.T, data []byte) map[string]string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "000003.log"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := recover.Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	return res.Values
}

func runCLI(t *testing.T, data []byte, extraArgs ...string) (int, string, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "000003.log"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	args := append([]string{dir}, extraArgs...)
	var out, errBuf bytes.Buffer
	code := recover.Run(args, &out, &errBuf)
	return code, out.String(), errBuf.String()
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(buf.String(), "\n")
}

func TestLastWriteWinsAndUTF16(t *testing.T) {
	t.Parallel()
	oldJSON := `{"v": 2, "state": {"nodes": []}}`
	newJSON := `{"v": 2, "state": {"nodes": [{"id": "箱"}]}}`
	data := buildLogFile([][]byte{
		buildBatch(1, []recover.KV{
			{Key: lsKey("pjp-arch-editor:a", ""), Value: lsVal(oldJSON, false)},
		}),
		buildBatch(2, []recover.KV{
			{Key: lsKey("other-key", ""), Value: lsVal("x", false)},
			{Key: lsKey("pjp-arch-editor:a", ""), Value: lsVal(newJSON, true)},
		}),
	})
	got := scanBytes(t, data)
	want := map[string]string{"pjp-arch-editor:a": newJSON}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRecordSplitAcrossBlocks(t *testing.T) {
	t.Parallel()
	type node struct {
		ID    string `json:"id"`
		Label string `json:"label"`
	}
	nodes := make([]node, 800)
	for i := range nodes {
		nodes[i] = node{ID: fmt.Sprintf("n%d", i), Label: strings.Repeat("名前", 20)}
	}
	big := mustJSON(t, map[string]any{
		"v":     2,
		"state": map[string]any{"nodes": nodes},
	})
	if len(big)*2 <= 2*recover.BlockSize {
		t.Fatalf("expected payload > 2 blocks so MIDDLE appears, got %d", len(big)*2)
	}
	data := buildLogFile([][]byte{
		buildBatch(1, []recover.KV{
			{Key: lsKey("pjp-arch-editor:big", ""), Value: lsVal(big, true)},
		}),
	})
	got := scanBytes(t, data)["pjp-arch-editor:big"]
	if got != big {
		t.Fatalf("split record mismatch (got len=%d, want len=%d)", len(got), len(big))
	}
}

func TestTwoDiagrams(t *testing.T) {
	t.Parallel()
	data := buildLogFile([][]byte{
		buildBatch(1, []recover.KV{
			{Key: lsKey("pjp-arch-editor:a", ""), Value: lsVal("{}", false)},
			{Key: lsKey("pjp-arch-editor:b", ""), Value: lsVal("[]", false)},
		}),
	})
	gotMap := scanBytes(t, data)
	var keys []string
	for k := range gotMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	want := []string{"pjp-arch-editor:a", "pjp-arch-editor:b"}
	if !reflect.DeepEqual(keys, want) {
		t.Fatalf("got %v, want %v", keys, want)
	}
}

func TestNewPrefixGitHubPagesAndLegacyCoexist(t *testing.T) {
	t.Parallel()
	pagesOrigin := "https://pollenjp.github.io"
	vPjpd := `{"v":2,"saved":"2026-12-20T10:00:00Z","state":{"nodes":[{"id":"gw"}]}}`
	vMid := `{"v":2,"saved":"2026-12-08T10:00:00Z","state":{"nodes":[{"id":"api"}]}}`
	vOld := `{"v":2,"saved":"2026-12-07T09:00:00Z","state":{"nodes":[{"id":"db"}]}}`
	data := buildLogFile([][]byte{
		buildBatch(1, []recover.KV{
			{Key: lsKey("pjpd:lang", pagesOrigin), Value: lsVal("ja", false)},
			{Key: lsKey("pjpd:theme", pagesOrigin), Value: lsVal("dark", false)},
			{Key: lsKey("pjpd:toolbar", pagesOrigin), Value: lsVal("compact", false)},
			{Key: lsKey("pjpd:system:view", pagesOrigin), Value: lsVal(`{"all":true}`, false)},
			{Key: lsKey("arch-diagram-editor:lang", pagesOrigin), Value: lsVal("ja", false)},
			{Key: lsKey("arch-diagram-editor:theme", pagesOrigin), Value: lsVal("light", false)},
			{Key: lsKey("arch-diagram-editor:toolbar", pagesOrigin), Value: lsVal("full", false)},
			{Key: lsKey("arch-diagram-editor:webapp:view", pagesOrigin), Value: lsVal(`{"all":true}`, false)},
			{Key: lsKey("pjp-arch-editor:legacy:view", "file://"), Value: lsVal(`{"all":false}`, false)},
			{Key: lsKey("pjpd:system", pagesOrigin), Value: lsVal(vPjpd, false)},
			{Key: lsKey("arch-diagram-editor:webapp", pagesOrigin), Value: lsVal(vMid, false)},
			{Key: lsKey("pjp-arch-editor:legacy", "file://"), Value: lsVal(vOld, false)},
		}),
	})
	got := scanBytes(t, data)
	want := map[string]string{
		"pjpd:system":                vPjpd,
		"arch-diagram-editor:webapp": vMid,
		"pjp-arch-editor:legacy":     vOld,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestCLIListAndSingleAutoSelectIgnoresAuxiliaryKeys(t *testing.T) {
	t.Parallel()
	pagesOrigin := "https://pollenjp.github.io"
	payload := `{"v":2,"saved":"2026-12-20T11:22:33Z","state":{"nodes":[{"id":"web"}]}}`
	data := buildLogFile([][]byte{
		buildBatch(1, []recover.KV{
			{Key: lsKey("pjpd:lang", pagesOrigin), Value: lsVal("ja", false)},
			{Key: lsKey("pjpd:theme", pagesOrigin), Value: lsVal("dark", false)},
			{Key: lsKey("pjpd:toolbar", pagesOrigin), Value: lsVal("1", false)},
			{Key: lsKey("pjpd:only:view", pagesOrigin), Value: lsVal(`{"all":true}`, false)},
			{Key: lsKey("arch-diagram-editor:lang", pagesOrigin), Value: lsVal("ja", false)},
			{Key: lsKey("pjpd:only", pagesOrigin), Value: lsVal(payload, false)},
		}),
	})
	code, out, errStr := runCLI(t, data, "--list")
	if code != 0 {
		t.Fatalf("expected 0, got %d: %s", code, errStr)
	}
	if strings.TrimSpace(out) != "pjpd:only\t2026-12-20T11:22:33Z" {
		t.Fatalf("unexpected --list output: %q", out)
	}

	// 補助キー (:lang / :theme / :toolbar / :view) があっても図が 1 件だけなら --key 省略で自動選択される
	code, out, errStr = runCLI(t, data, "--state-only")
	if code != 0 {
		t.Fatalf("expected 0, got %d: %s", code, errStr)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("invalid json %q: %v", out, err)
	}
	wantJSON := "{\n \"nodes\": [\n  {\n   \"id\": \"web\"\n  }\n ]\n}\n"
	if out != wantJSON {
		t.Fatalf("indent=1 output mismatch:\ngot:\n%q\nwant:\n%q", out, wantJSON)
	}
}

func TestCLIKeyResolutionNewAndLegacy(t *testing.T) {
	t.Parallel()
	pagesOrigin := "https://pollenjp.github.io"
	pjpdSame := `{"v":2,"saved":"2026-12-20T12:00:00Z","state":{"nodes":[{"id":"from-pjpd"}]}}`
	midSame := `{"v":2,"saved":"2026-12-08T12:00:00Z","state":{"nodes":[{"id":"from-arch-diagram"}]}}`
	oldSame := `{"v":2,"saved":"2026-12-06T12:00:00Z","state":{"nodes":[{"id":"from-old"}]}}`
	midOnly := `{"v":2,"saved":"2026-12-08T13:00:00Z","state":{"nodes":[{"id":"mid-only"}]}}`
	oldOnly := `{"v":2,"saved":"2026-12-05T12:00:00Z","state":{"nodes":[{"id":"legacy-only"}]}}`

	data := buildLogFile([][]byte{
		buildBatch(1, []recover.KV{
			{Key: lsKey("pjp-arch-editor:same", "file://"), Value: lsVal(oldSame, false)},
			{Key: lsKey("arch-diagram-editor:same", pagesOrigin), Value: lsVal(midSame, false)},
			{Key: lsKey("pjpd:same", pagesOrigin), Value: lsVal(pjpdSame, false)},
			{Key: lsKey("arch-diagram-editor:mid-only", pagesOrigin), Value: lsVal(midOnly, false)},
			{Key: lsKey("pjp-arch-editor:old-only", "file://"), Value: lsVal(oldOnly, false)},
		}),
	})

	cases := []struct {
		key    string
		wantID string
	}{
		{"same", "from-pjpd"},
		{"mid-only", "mid-only"},
		{"old-only", "legacy-only"},
		{"pjpd:same", "from-pjpd"},
		{"arch-diagram-editor:same", "from-arch-diagram"},
		{"pjp-arch-editor:same", "from-old"},
	}
	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			code, out, errStr := runCLI(t, data, "--key", tc.key, "--state-only")
			if code != 0 {
				t.Fatalf("expected 0 for %s, got %d: %s", tc.key, code, errStr)
			}
			if !strings.Contains(out, fmt.Sprintf(`"id": %q`, tc.wantID)) {
				t.Fatalf("expected id %q in output:\n%s", tc.wantID, out)
			}
		})
	}

	// 存在しないキーは終了コード 1 で全プレフィックス候補を案内
	code, _, errStr := runCLI(t, data, "--key", "missing")
	if code != 1 {
		t.Fatalf("expected 1, got %d", code)
	}
	for _, needle := range []string{"pjpd:missing", "arch-diagram-editor:missing", "pjp-arch-editor:missing"} {
		if !strings.Contains(errStr, needle) {
			t.Fatalf("missing %q in stderr: %q", needle, errStr)
		}
	}

	// 複数キーありで --key 省略は終了コード 1 でキー一覧を案内
	code, _, errStr = runCLI(t, data)
	if code != 1 || !strings.Contains(errStr, "キーを --key で選んでください: pjp-arch-editor:same, arch-diagram-editor:same, pjpd:same") {
		t.Fatalf("unexpected multi-key error (code=%d): %q", code, errStr)
	}

	// 存在しないディレクトリは終了コード 2
	var out, errBuf bytes.Buffer
	if rc := recover.Run([]string{filepath.Join(t.TempDir(), "nope")}, &out, &errBuf); rc != 2 {
		t.Fatalf("expected 2 for missing dir, got %d", rc)
	}
}
