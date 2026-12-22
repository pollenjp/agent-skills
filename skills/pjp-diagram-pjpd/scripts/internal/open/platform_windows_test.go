//go:build windows

package open_test

import (
	"os"
	"strings"
	"testing"

	"pjp-diagram-pjpd/scripts/internal/open"
)

func TestWindowsAssocQueryStringW(t *testing.T) {
	t.Parallel()

	// 未知のスキームでは空文字が返る
	if got := open.GetAssocCommand("nonexistent-scheme-pjpd-test"); got != "" {
		t.Fatalf("expected empty assoc command for unknown scheme, got %q", got)
	}

	d := open.DefaultDeps()
	for _, scheme := range []string{"http", "https"} {
		b := d.DefaultBrowser(scheme)
		if b != nil {
			if !strings.HasSuffix(strings.ToLower(b.Exe), ".exe") {
				t.Fatalf("resolved %s browser is not .exe: %q", scheme, b.Exe)
			}
			info, err := os.Stat(b.Exe)
			if err != nil || info.IsDir() {
				t.Fatalf("resolved %s browser does not exist: %q (%v)", scheme, b.Exe, err)
			}
			if !strings.Contains(b.ArgsTemplate, "%1") {
				t.Fatalf("resolved %s browser missing %%1: %q", scheme, b.ArgsTemplate)
			}
		}
	}
}
