package main

import (
	"bytes"
	"errors"
	"flag"
	"strings"
	"testing"
)

// TestParseCLIArgs drives parseCLIArgs directly (no TUI, no os.Exit) to check
// -version parsing, the -h/-help sentinel, and unknown-flag errors.
func TestParseCLIArgs(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		wantVersion bool
		wantHelp    bool // expect flag.ErrHelp
		wantErr     bool // expect a non-help parse error
	}{
		{name: "no args", args: []string{}},
		{name: "-version", args: []string{"-version"}, wantVersion: true},
		{name: "--version", args: []string{"--version"}, wantVersion: true},
		{name: "-version=false", args: []string{"-version=false"}},
		{name: "-help", args: []string{"-help"}, wantHelp: true},
		{name: "-h", args: []string{"-h"}, wantHelp: true},
		{name: "unknown flag", args: []string{"-bogus"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			got, err := parseCLIArgs(tt.args, &out)
			switch {
			case tt.wantHelp:
				if !errors.Is(err, flag.ErrHelp) {
					t.Fatalf("err = %v, want flag.ErrHelp", err)
				}
				if !strings.Contains(out.String(), "-version") {
					t.Errorf("usage output should mention -version, got %q", out.String())
				}
			case tt.wantErr:
				if err == nil {
					t.Fatal("expected an error, got nil")
				}
				if errors.Is(err, flag.ErrHelp) {
					t.Fatalf("err = %v, want a parse error, not ErrHelp", err)
				}
			default:
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if got != tt.wantVersion {
					t.Fatalf("showVersion = %v, want %v", got, tt.wantVersion)
				}
			}
		})
	}
}
