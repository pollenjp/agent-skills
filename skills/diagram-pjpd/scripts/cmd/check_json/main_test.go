package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectJSON(t *testing.T) {
	t.Parallel()

	validCases := []struct {
		name      string
		input     []byte
		hasEditor bool
		nSteps    int
	}{
		{
			name:      "object_with_editor_and_steps",
			input:     []byte(`{"editor":{"name":"pJPD"},"steps":[{},{},{}]}`),
			hasEditor: true,
			nSteps:    3,
		},
		{
			name:      "object_without_editor_no_steps",
			input:     []byte(`{"id":"x","nodes":[]}`),
			hasEditor: false,
			nSteps:    0,
		},
		{
			name:      "steps_null_or_non_array_is_zero",
			input:     []byte(`{"editor":null,"steps":null}`),
			hasEditor: true,
			nSteps:    0,
		},
		{
			name:      "top_level_array",
			input:     []byte("[]\n"),
			hasEditor: false,
			nSteps:    0,
		},
		{
			name:      "utf8_bom_and_crlf",
			input:     append([]byte{0xEF, 0xBB, 0xBF}, []byte("{\r\n  \"editor\": {},\r\n  \"steps\": [1]\r\n}\r\n")...),
			hasEditor: true,
			nSteps:    1,
		},
	}

	for _, tc := range validCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			gotEd, gotSteps, err := inspectJSON(tc.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if gotEd != tc.hasEditor || gotSteps != tc.nSteps {
				t.Fatalf("got (%v, %d), want (%v, %d)", gotEd, gotSteps, tc.hasEditor, tc.nSteps)
			}
		})
	}

	invalidCases := []struct {
		name  string
		input []byte
	}{
		{"empty", []byte("")},
		{"whitespace_only", []byte("  \r\n\t ")},
		{"bom_only", []byte{0xEF, 0xBB, 0xBF}},
		{"unclosed", []byte("{bad")},
		{"trailing_comma", []byte(`{"a": 1,}`)},
		{"extra_value", []byte(`{"a":1}{"b":2}`)},
		{"invalid_utf8", []byte{'"', 0xff, '"'}},
	}

	for _, tc := range invalidCases {
		t.Run("invalid_"+tc.name, func(t *testing.T) {
			t.Parallel()
			if _, _, err := inspectJSON(tc.input); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestRunCLI(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	okFile := filepath.Join(dir, "ok.json")
	if err := os.WriteFile(okFile, []byte(`{"editor":{},"steps":[1,2]}`), 0o600); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	if code := run([]string{okFile}, &out, &errBuf); code != 0 {
		t.Fatalf("expected 0, got %d (stderr=%s)", code, errBuf.String())
	}
	if strings.TrimSpace(out.String()) != "1 2" {
		t.Fatalf("unexpected stdout: %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := run(nil, &out, &errBuf); code != 2 {
		t.Fatalf("expected 2 for missing args, got %d", code)
	}

	out.Reset()
	errBuf.Reset()
	if code := run([]string{filepath.Join(dir, "missing.json")}, &out, &errBuf); code != 1 {
		t.Fatalf("expected 1 for missing file, got %d", code)
	}
}
