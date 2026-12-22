//go:build !windows

package open

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

func defaultLookPath(name string) (string, error) {
	return exec.LookPath(name)
}

func defaultIsWSL() bool {
	if os.Getenv("WSL_DISTRO_NAME") != "" {
		return true
	}
	data, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(string(data)), "microsoft")
}

func defaultWSLPathWin(linuxPath string) (string, error) {
	out, err := exec.Command("wslpath", "-w", linuxPath).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(out), "\r\n"), nil
}

func scriptsModuleDir() (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", errors.New("runtime.Caller failed")
	}
	// internal/open/platform_unix.go -> scripts
	dir := filepath.Dir(filepath.Dir(filepath.Dir(file)))
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err != nil {
		return "", fmt.Errorf("go.mod が見つかりません: %s", dir)
	}
	return dir, nil
}

func defaultWSLOpen(opts Options, absPath string, stdout, stderr io.Writer) int {
	winPath, err := defaultWSLPathWin(absPath)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "open: wslpath -w に失敗しました: %v\n", err)
		return 1
	}
	modDir, err := scriptsModuleDir()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "open: WSL 向け Windows バイナリのビルド元が見つかりません: %v\n", err)
		return 1
	}

	tmpDir, err := os.MkdirTemp("", "pjpd-open-wsl-*")
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "open: 一時ディレクトリを作れません: %v\n", err)
		return 1
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	winArch := "amd64"
	if runtime.GOARCH == "arm64" {
		winArch = "arm64"
	}
	exePath := filepath.Join(tmpDir, "pjpd-open.exe")
	buildCmd := exec.Command("go", "-C", modDir, "build", "-o", exePath, "./cmd/open")
	buildCmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH="+winArch, "CGO_ENABLED=0")
	if buildOut, err := buildCmd.CombinedOutput(); err != nil {
		_, _ = fmt.Fprintf(stderr, "open: WSL 向け Windows バイナリのビルドに失敗しました: %v\n%s", err, string(buildOut))
		return 1
	}

	winArgs := []string{"--lang", opts.Lang, "--base-url", opts.BaseURL}
	if opts.StepGiven {
		winArgs = append(winArgs, "--step", opts.StepRaw)
	}
	if opts.MaxURLGiven {
		winArgs = append(winArgs, "--max-url", strconv.Itoa(opts.MaxURL))
	}
	winArgs = append(winArgs, winPath)

	runCmd := exec.Command(exePath, winArgs...)
	if info, err := os.Stat("/mnt/c"); err == nil && info.IsDir() {
		runCmd.Dir = "/mnt/c"
	}
	runCmd.Stdout = stdout
	runCmd.Stderr = stderr
	if err := runCmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode()
		}
		_, _ = fmt.Fprintf(stderr, "open: Windows 側バイナリの起動に失敗しました: %v\n", err)
		return 1
	}
	return 0
}

func defaultOpenXDG(targetURL string) error {
	cmd := exec.Command("xdg-open", targetURL)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd.Start()
}

func defaultOpenMac(targetURL string) error {
	return exec.Command("open", targetURL).Run()
}

func defaultCopyClipboard(text string) bool {
	runClip := func(name string, args ...string) bool {
		if _, err := exec.LookPath(name); err != nil {
			return false
		}
		cmd := exec.Command(name, args...)
		cmd.Stdin = bytes.NewBufferString(text)
		return cmd.Run() == nil
	}

	if os.Getenv("WAYLAND_DISPLAY") != "" && runClip("wl-copy") {
		return true
	}
	if os.Getenv("DISPLAY") != "" {
		if runClip("xclip", "-selection", "clipboard") {
			return true
		}
		if runClip("xsel", "--clipboard", "--input") {
			return true
		}
	}
	return runClip("pbcopy")
}

func defaultBrowser(string) *BrowserCommand {
	return nil
}

func defaultStartDetached(string, string) error {
	return errors.New("StartDetached is Windows-only")
}

func defaultOpenShell(string) error {
	return errors.New("OpenShell is Windows-only")
}

func defaultExpandWinEnv(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '%' {
			if end := strings.IndexByte(s[i+1:], '%'); end > 0 {
				name := s[i+1 : i+1+end]
				if val, ok := os.LookupEnv(name); ok {
					b.WriteString(val)
					i += end + 2
					continue
				}
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}
