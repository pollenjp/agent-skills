// 試験の土台: 雛形の scripts/ を写した、一時的な git の repo を作る。
//
// 雛形 (assets/review-skill) の場所は、環境変数 REF_REVIEW_SKELETON (tests/run.sh が渡す) か、この試験の隣の
// ../assets/review-skill。git の設定は、流す人の設定 (署名・既定の branch など) に左右されないように、一時的なものに替える。
package refreview_test

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

var (
	goCacheOnce sync.Once
	goCacheVal  string
	goModVal    string
)

func inheritedGoCaches() (string, string) {
	goCacheOnce.Do(func() {
		if out, err := exec.Command("go", "env", "GOCACHE").Output(); err == nil {
			goCacheVal = strings.TrimSpace(string(out))
		}
		if out, err := exec.Command("go", "env", "GOMODCACHE").Output(); err == nil {
			goModVal = strings.TrimSpace(string(out))
		}
	})
	return goCacheVal, goModVal
}

const demoSkill = "demo-ref-review"

func testsDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(file))
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func skeletonDir(t *testing.T) string {
	t.Helper()
	if env := os.Getenv("REF_REVIEW_SKELETON"); env != "" {
		abs, err := filepath.Abs(env)
		if err != nil {
			t.Fatal(err)
		}
		if r, err := filepath.EvalSymlinks(abs); err == nil {
			return r
		}
		return abs
	}
	p := filepath.Join(filepath.Dir(testsDir(t)), "assets", "review-skill")
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.Walk(src, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer func() { _ = in.Close() }()
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode()&0o777)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			_ = out.Close()
			return err
		}
		return out.Close()
	})
	if err != nil {
		t.Fatalf("copyTree(%s -> %s): %v", src, dst, err)
	}
}

type procResult struct {
	code   int
	stdout string
	stderr string
}

func (p procResult) combined() string {
	return p.stdout + p.stderr
}

type repoCase struct {
	t          *testing.T
	tmp        string
	repo       string
	skillDir   string
	scriptsDir string
	baseEnv    map[string]string
}

func newRepoCase(t *testing.T) *repoCase {
	t.Helper()
	rawTmp := t.TempDir()
	tmp, err := filepath.EvalSymlinks(rawTmp)
	if err != nil {
		tmp = rawTmp
	}
	home := filepath.Join(tmp, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	gitconfig := filepath.Join(home, ".gitconfig")
	cfgText := "[user]\n\tname = test\n\temail = test@example.com\n[init]\n\tdefaultBranch = main\n[commit]\n\tgpgsign = false\n"
	if err := os.WriteFile(gitconfig, []byte(cfgText), 0o600); err != nil {
		t.Fatal(err)
	}

	envMap := make(map[string]string)
	for _, kv := range os.Environ() {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || strings.HasPrefix(k, "GIT_") || k == "PWD" || k == "REF_REVIEW_CWD" {
			continue
		}
		envMap[k] = v
	}
	envMap["HOME"] = home
	envMap["XDG_CONFIG_HOME"] = filepath.Join(home, ".config")
	envMap["GIT_CONFIG_NOSYSTEM"] = "1"
	envMap["GIT_CONFIG_GLOBAL"] = gitconfig
	if gc, gmc := inheritedGoCaches(); gc != "" {
		envMap["GOCACHE"] = gc
		if gmc != "" {
			envMap["GOMODCACHE"] = gmc
		}
	}

	repo := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	skillDir := filepath.Join(repo, ".claude", "skills", demoSkill)
	scriptsDir := filepath.Join(skillDir, "scripts")

	rc := &repoCase{
		t:          t,
		tmp:        tmp,
		repo:       repo,
		skillDir:   skillDir,
		scriptsDir: scriptsDir,
		baseEnv:    envMap,
	}

	rc.gitIn(repo, "init", "-q")
	copyTree(t, filepath.Join(skeletonDir(t), "scripts"), scriptsDir)
	rc.write(filepath.ToSlash(filepath.Join(".claude", "skills", demoSkill, "SKILL.md")),
		"---\nname: "+demoSkill+"\ndescription: test\n---\n")
	rc.commitAll("init")
	return rc
}

func (rc *repoCase) envSlice(cwd string, extra map[string]string) []string {
	m := make(map[string]string, len(rc.baseEnv)+len(extra)+2)
	for k, v := range rc.baseEnv {
		m[k] = v
	}
	m["PWD"] = cwd
	for k, v := range extra {
		m[k] = v
	}
	out := make([]string, 0, len(m))
	for k, v := range m {
		out = append(out, k+"="+v)
	}
	return out
}

func (rc *repoCase) git(args ...string) string {
	rc.t.Helper()
	return rc.gitIn(rc.repo, args...)
}

func (rc *repoCase) gitIn(cwd string, args ...string) string {
	rc.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = cwd
	cmd.Env = rc.envSlice(cwd, nil)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		rc.t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}
	return stdout.String()
}

func (rc *repoCase) write(relPath, content string) {
	rc.t.Helper()
	full := filepath.Join(rc.repo, filepath.FromSlash(relPath))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		rc.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		rc.t.Fatal(err)
	}
}

func (rc *repoCase) edit(relPath, oldStr, newStr string) {
	rc.t.Helper()
	full := filepath.Join(rc.repo, filepath.FromSlash(relPath))
	raw, err := os.ReadFile(full)
	if err != nil {
		rc.t.Fatal(err)
	}
	updated := strings.ReplaceAll(string(raw), oldStr, newStr)
	if err := os.WriteFile(full, []byte(updated), 0o644); err != nil {
		rc.t.Fatal(err)
	}
}

func (rc *repoCase) commitAll(message string) {
	rc.t.Helper()
	rc.git("add", "-A")
	rc.git("commit", "-q", "-m", message)
}

func (rc *repoCase) runToolIn(scriptsDir, toolName, cwd string, stdin []byte, args ...string) procResult {
	rc.t.Helper()
	if cwd == "" {
		cwd = rc.repo
	}
	fullArgs := append([]string{"-C", scriptsDir, "tool", toolName}, args...)
	cmd := exec.Command("go", fullArgs...)
	cmd.Dir = cwd
	cmd.Env = rc.envSlice(cwd, nil)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		} else {
			rc.t.Fatalf("go -C %s tool %s failed: %v", scriptsDir, toolName, err)
		}
	}
	return procResult{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

func (rc *repoCase) runGate(args ...string) procResult {
	rc.t.Helper()
	return rc.runToolIn(rc.scriptsDir, "pr_gate", rc.repo, nil, args...)
}

func (rc *repoCase) runChecker(args ...string) procResult {
	rc.t.Helper()
	return rc.runToolIn(rc.scriptsDir, "check_ifchange", rc.repo, nil, args...)
}
