package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseArgs(t *testing.T) {
	args, err := parseArgs([]string{"https://example.com", "--out", "/tmp/x", "--download-fonts"})
	if err != nil {
		t.Fatal(err)
	}
	if args.url != "https://example.com" || args.outDir != "/tmp/x" || !args.downloadFonts {
		t.Fatalf("%#v", args)
	}
	_, err = parseArgs([]string{"--unknown"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestHelpExitZero(t *testing.T) {
	if os.Getenv("SKRUB_HELP_SUBPROCESS") == "1" {
		os.Exit(run([]string{"--help"}))
	}
	cmd := exec.Command(os.Args[0], "-test.run=TestHelpExitZero")
	cmd.Env = append(os.Environ(), "SKRUB_HELP_SUBPROCESS=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(string(out), "skrub-extracts — capture design tokens") {
		t.Fatalf("help text missing: %s", out)
	}
}

func TestCLIBinaryHelp(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "skrub-extracts")
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Dir = "."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	out, err := exec.Command(bin, "--help").CombinedOutput()
	if err != nil {
		t.Fatal(err, string(out))
	}
	if !strings.Contains(string(out), "--download-fonts") {
		t.Fatal(string(out))
	}
}
