package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func Test_tabsToTwoSpaces(t *testing.T) {
	tests := []struct {
		name  string
		input []byte
		want  []byte
	}{
		{name: "empty", input: []byte{}, want: []byte{}},
		{name: "no tabs", input: []byte("  hello\nworld"), want: []byte("  hello\nworld")},
		{name: "single leading tab", input: []byte("\tfoo"), want: []byte("  foo")},
		{name: "multiple consecutive tabs", input: []byte("\t\t\tfoo"), want: []byte("      foo")},
		{name: "mixed tabs and crlf", input: []byte("a\tb\r\n\tc\n"), want: []byte("a  b\r\n  c\n")},
		{name: "utf8 content", input: []byte("\t你好\t世界\n"), want: []byte("  你好  世界\n")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tabsToTwoSpaces(tt.input)
			if !bytes.Equal(got, tt.want) {
				t.Errorf("tabsToTwoSpaces(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func Test_fileTabToSpaces(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.go")

	if err := os.WriteFile(path, []byte("func main() {\n\tprintln(\"hi\")\n}\n"), 0o644); err != nil {
		t.Fatalf("write test file: %v", err)
	}

	if err := fileTabToSpaces(path); err != nil {
		t.Fatalf("fileTabToSpaces: %v", err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read converted file: %v", err)
	}

	want := []byte("func main() {\n  println(\"hi\")\n}\n")
	if !bytes.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func Test_tabCmdRun_singleFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.txt")

	if err := os.WriteFile(path, []byte("\thello\t\n"), 0o644); err != nil {
		t.Fatalf("write test file: %v", err)
	}

	if err := tabCmd.Flags().Set("all", "false"); err != nil {
		t.Fatalf("reset all flag: %v", err)
	}

	tabCmdRun(tabCmd, []string{path})

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read converted file: %v", err)
	}

	want := []byte("  hello  \n")
	if !bytes.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func Test_tabCmdRun_all(t *testing.T) {
	dir := t.TempDir()
	subDir := filepath.Join(dir, "sub")
	gitDir := filepath.Join(dir, ".git")

	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("mkdir sub: %v", err)
	}
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}

	goFile := filepath.Join(subDir, "main.go")
	binFile := filepath.Join(dir, "data.bin")
	gitFile := filepath.Join(gitDir, "config")

	if err := os.WriteFile(goFile, []byte("\treturn\n"), 0o644); err != nil {
		t.Fatalf("write goFile: %v", err)
	}
	if err := os.WriteFile(binFile, []byte("\tbinary\n"), 0o644); err != nil {
		t.Fatalf("write binFile: %v", err)
	}
	if err := os.WriteFile(gitFile, []byte("\tgitconfig\n"), 0o644); err != nil {
		t.Fatalf("write gitFile: %v", err)
	}

	if err := convertAllTabsInDir(dir); err != nil {
		t.Fatalf("convertAllTabsInDir: %v", err)
	}

	gotGo, err := os.ReadFile(goFile)
	if err != nil {
		t.Fatalf("read goFile: %v", err)
	}
	if !bytes.Equal(gotGo, []byte("  return\n")) {
		t.Errorf("goFile = %q, want %q", gotGo, "  return\n")
	}

	gotBin, err := os.ReadFile(binFile)
	if err != nil {
		t.Fatalf("read binFile: %v", err)
	}
	if !bytes.Equal(gotBin, []byte("\tbinary\n")) {
		t.Errorf("binFile = %q, want %q (unchanged)", gotBin, "\tbinary\n")
	}

	gotGit, err := os.ReadFile(gitFile)
	if err != nil {
		t.Fatalf("read gitFile: %v", err)
	}
	if !bytes.Equal(gotGit, []byte("\tgitconfig\n")) {
		t.Errorf("gitFile = %q, want %q (unchanged)", gotGit, "\tgitconfig\n")
	}
}
