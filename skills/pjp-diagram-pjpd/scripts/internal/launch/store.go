package launch

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// record は、launcher が起こした窓 1 つの控え。
//
// 送り先は、次に同じ図を開くときに「今の会話に送る窓か」を比べて伝えるためだけに写す。ここから送るコマンドを組み立てない:
// 送り先を決めるのは、窓を起こしたときの引数だけにして、ディスクのファイルを書き換えられても送り先が変わらないようにする。
type record struct {
	File   string  `json:"file"`
	Window Proc    `json:"window"`
	Target *Target `json:"target,omitempty"`
	Bridge string  `json:"bridge,omitempty"`
}

// store は、控え (windows/) と橋の実行ファイル (bin/) の置き場。
type store struct{ dir string }

func (s store) windows() string { return filepath.Join(s.dir, "windows") }
func (s store) bridges() string { return filepath.Join(s.dir, "bin") }

// openWindows は、まだ開いている窓の控えを返し、閉じた窓の控えは消す。読めない控えがあれば誤りも返す (読めた分は返す)。
func (s store) openWindows(alive func(Proc) bool) ([]record, error) {
	entries, err := os.ReadDir(s.windows())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var records []record
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".json" {
			continue
		}
		path := filepath.Join(s.windows(), e.Name())
		raw, readErr := os.ReadFile(path)
		var r record
		if readErr == nil {
			readErr = json.Unmarshal(raw, &r)
		}
		switch {
		case readErr != nil:
			err = errors.Join(err, readErr)
		case alive(r.Window):
			records = append(records, r)
		default:
			_ = os.Remove(path)
		}
	}
	return records, err
}

func (s store) save(r record) error {
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	name := fmt.Sprintf("%d-%d.json", r.Window.PID, r.Window.Start)
	return writeFile(filepath.Join(s.windows(), name), append(raw, '\n'), 0o600)
}

// installBridge は、動いている自分を、窓より長く残る場所へ写す。`go tool` の実行ファイルは一時の場所にあり、終わると消える。
// 名前に中身のハッシュを入れるので、skill が新しくなって橋が変わっても、開いている窓の橋はそのまま残る。
func (s store) installBridge(self string) (string, error) {
	raw, err := os.ReadFile(self)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	path := filepath.Join(s.bridges(), fmt.Sprintf("pjpd-send-%x%s", sum[:6], filepath.Ext(self)))
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, raw) {
		return path, nil
	}
	return path, writeFile(path, raw, 0o700)
}

// dropBridges は、開いている窓が使っていない橋 (keep を除く) を消す。
func (s store) dropBridges(open []record, keep string) {
	used := func(path string) bool {
		if strings.EqualFold(path, keep) {
			return true
		}
		for _, r := range open {
			if strings.EqualFold(path, r.Bridge) {
				return true
			}
		}
		return false
	}
	entries, _ := os.ReadDir(s.bridges())
	for _, e := range entries {
		if path := filepath.Join(s.bridges(), e.Name()); !used(path) {
			_ = os.Remove(path)
		}
	}
}

// writeFile は、書きかけを読まれないよう、隣に書いてから名前を替える。
func writeFile(path string, content []byte, mode fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(content)
	if err := errors.Join(err, tmp.Close(), os.Chmod(tmp.Name(), mode)); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
