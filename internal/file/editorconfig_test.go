package file

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLoadEditorConfig(t *testing.T) {
	t.Run("missing .editorconfig", func(t *testing.T) {
		dir := t.TempDir()
		ec, found, err := LoadEditorConfig(dir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if found {
			t.Fatal("expected found=false when .editorconfig is missing")
		}
		if ec != nil {
			t.Fatal("expected nil EditorConfig when .editorconfig is missing")
		}
	})

	t.Run("present .editorconfig", func(t *testing.T) {
		dir := t.TempDir()
		content := "root = true\n\n[*]\nend_of_line = lf\n"
		if err := os.WriteFile(filepath.Join(dir, ".editorconfig"), []byte(content), 0o644); err != nil {
			t.Fatalf("write .editorconfig: %v", err)
		}

		ec, found, err := LoadEditorConfig(dir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !found {
			t.Fatal("expected found=true")
		}
		if ec == nil {
			t.Fatal("expected non-nil EditorConfig")
		}

		eol, matched := ec.EndOfLineForFile(dir, filepath.Join(dir, "main.go"))
		if !matched || eol != EndOfLineLF {
			t.Fatalf("got (%v, %v), want (EndOfLineLF, true)", eol, matched)
		}
	})
}

func TestParseEditorConfigAndEndOfLineForFile(t *testing.T) {
	t.Run("standard repo config with section inheritance", func(t *testing.T) {
		cfg := `root = true

[*]
indent_style = space
indent_size = 4
end_of_line = lf

[*.md]
indent_size = 2
trim_trailing_whitespace = false

# Files that should use CRLF line endings
[*.{csv,bat,cmd,ps1,sln,slnx,csproj}]
end_of_line = crlf
`
		ec, err := ParseEditorConfig([]byte(cfg))
		if err != nil {
			t.Fatalf("ParseEditorConfig error: %v", err)
		}

		root := t.TempDir()
		tests := []struct {
			path        string
			wantEOL     EndOfLine
			wantMatched bool
		}{
			{"main.go", EndOfLineLF, true},
			{filepath.Join("docs", "README.md"), EndOfLineLF, true},
			{filepath.Join("scripts", "build.bat"), EndOfLineCRLF, true},
			{filepath.Join("app", "App.csproj"), EndOfLineCRLF, true},
		}

		for _, tt := range tests {
			gotEOL, gotMatched := ec.EndOfLineForFile(root, tt.path)
			if gotMatched != tt.wantMatched || gotEOL != tt.wantEOL {
				t.Errorf("%s: got (%v, %v), want (%v, %v)", tt.path, gotEOL, gotMatched, tt.wantEOL, tt.wantMatched)
			}
		}
	})

	t.Run("UTF-8 BOM, CRLF, comments, and case insensitivity", func(t *testing.T) {
		cfg := "\xEF\xBB\xBF# comment\r\n; semicolon comment\r\nroot = true\r\n\r\n[*]\r\nEND_OF_LINE = LF\r\n\r\n[*.bat]\r\nEnd_Of_Line = CRLF\r\n"
		ec, err := ParseEditorConfig([]byte(cfg))
		if err != nil {
			t.Fatalf("ParseEditorConfig error: %v", err)
		}

		root := t.TempDir()
		if eol, matched := ec.EndOfLineForFile(root, "a.go"); !matched || eol != EndOfLineLF {
			t.Errorf("a.go: got (%v, %v), want (EndOfLineLF, true)", eol, matched)
		}
		if eol, matched := ec.EndOfLineForFile(root, "run.bat"); !matched || eol != EndOfLineCRLF {
			t.Errorf("run.bat: got (%v, %v), want (EndOfLineCRLF, true)", eol, matched)
		}
	})

	t.Run("unset and cr values", func(t *testing.T) {
		cfg := `[*]
end_of_line = lf

[legacy/*.txt]
end_of_line = unset

[mac/*.txt]
end_of_line = cr
`
		ec, err := ParseEditorConfig([]byte(cfg))
		if err != nil {
			t.Fatalf("ParseEditorConfig error: %v", err)
		}

		root := t.TempDir()
		if eol, matched := ec.EndOfLineForFile(root, "legacy/data.txt"); !matched || eol != EndOfLineUnset {
			t.Errorf("legacy/data.txt: got (%v, %v), want (EndOfLineUnset, true)", eol, matched)
		}
		if eol, matched := ec.EndOfLineForFile(root, "mac/data.txt"); !matched || eol != EndOfLineCR {
			t.Errorf("mac/data.txt: got (%v, %v), want (EndOfLineCR, true)", eol, matched)
		}
	})

	t.Run("partial config with no matching end_of_line", func(t *testing.T) {
		cfg := `[*.bat]
end_of_line = crlf
`
		ec, err := ParseEditorConfig([]byte(cfg))
		if err != nil {
			t.Fatalf("ParseEditorConfig error: %v", err)
		}

		root := t.TempDir()
		if eol, matched := ec.EndOfLineForFile(root, "main.go"); matched || eol != EndOfLineUnset {
			t.Errorf("main.go: got (%v, %v), want (EndOfLineUnset, false)", eol, matched)
		}
	})

	t.Run("glob features and UTF-8 filenames", func(t *testing.T) {
		cfg := `[/Makefile]
end_of_line = lf

[src/**/test.go]
end_of_line = lf

[docs/*.md]
end_of_line = lf

[file?.txt]
end_of_line = crlf

[log[0-9].txt]
end_of_line = crlf

[non[!0-9].txt]
end_of_line = lf

[{a,{b,c}}.cfg]
end_of_line = crlf

[part{1..3}.txt]
end_of_line = crlf

[{single}.txt]
end_of_line = crlf

[star\*.txt]
end_of_line = crlf

[brack\[1\].txt]
end_of_line = crlf

[中文.txt]
end_of_line = crlf
`
		ec, err := ParseEditorConfig([]byte(cfg))
		if err != nil {
			t.Fatalf("ParseEditorConfig error: %v", err)
		}

		root := t.TempDir()
		tests := []struct {
			path        string
			wantEOL     EndOfLine
			wantMatched bool
		}{
			{"Makefile", EndOfLineLF, true},
			{filepath.Join("sub", "Makefile"), EndOfLineUnset, false},
			{filepath.Join("src", "test.go"), EndOfLineLF, true},
			{filepath.Join("src", "a", "b", "test.go"), EndOfLineLF, true},
			{filepath.Join("docs", "guide.md"), EndOfLineLF, true},
			{filepath.Join("docs", "nested", "guide.md"), EndOfLineUnset, false},
			{"file1.txt", EndOfLineCRLF, true},
			{"file12.txt", EndOfLineUnset, false},
			{"log5.txt", EndOfLineCRLF, true},
			{"nonA.txt", EndOfLineLF, true},
			{"non5.txt", EndOfLineUnset, false},
			{"a.cfg", EndOfLineCRLF, true},
			{"b.cfg", EndOfLineCRLF, true},
			{"c.cfg", EndOfLineCRLF, true},
			{"part2.txt", EndOfLineCRLF, true},
			{"part4.txt", EndOfLineUnset, false},
			{"{single}.txt", EndOfLineCRLF, true},
			{"single.txt", EndOfLineUnset, false},
			{"star*.txt", EndOfLineCRLF, true},
			{"starX.txt", EndOfLineUnset, false},
			{"brack[1].txt", EndOfLineCRLF, true},
			{"中文.txt", EndOfLineCRLF, true},
		}

		for _, tt := range tests {
			gotEOL, gotMatched := ec.EndOfLineForFile(root, tt.path)
			if gotMatched != tt.wantMatched || gotEOL != tt.wantEOL {
				t.Errorf("%s: got (%v, %v), want (%v, %v)", tt.path, gotEOL, gotMatched, tt.wantEOL, tt.wantMatched)
			}
		}
	})

	t.Run("outside root returns unmatched", func(t *testing.T) {
		ec, err := ParseEditorConfig([]byte("[*]\nend_of_line = lf\n"))
		if err != nil {
			t.Fatalf("ParseEditorConfig error: %v", err)
		}

		root := t.TempDir()
		outside := filepath.Join(filepath.Dir(root), "outside.txt")
		if eol, matched := ec.EndOfLineForFile(root, outside); matched || eol != EndOfLineUnset {
			t.Errorf("outside: got (%v, %v), want (EndOfLineUnset, false)", eol, matched)
		}
	})

	t.Run("large and extreme numeric glob ranges", func(t *testing.T) {
		cfg := `[part{1..2000}.txt]
end_of_line = crlf

[rev{2000..1}.txt]
end_of_line = lf

[extreme{-9223372036854775808..9223372036854775807}.txt]
end_of_line = crlf

[*{10..20}.txt]
end_of_line = lf

[{{1..5},{1..10}}.txt]
end_of_line = crlf

[open{1..2000}*.txt]
end_of_line = lf
`
		ec, err := ParseEditorConfig([]byte(cfg))
		if err != nil {
			t.Fatalf("ParseEditorConfig error: %v", err)
		}

		root := t.TempDir()
		tests := []struct {
			path        string
			wantEOL     EndOfLine
			wantMatched bool
		}{
			{"part1.txt", EndOfLineCRLF, true},
			{"part1500.txt", EndOfLineCRLF, true},
			{"part2000.txt", EndOfLineCRLF, true},
			{"part0.txt", EndOfLineUnset, false},
			{"part2001.txt", EndOfLineUnset, false},
			{"part01500.txt", EndOfLineUnset, false},

			{"rev1500.txt", EndOfLineLF, true},
			{"rev2001.txt", EndOfLineUnset, false},

			{"extreme-9223372036854775808.txt", EndOfLineCRLF, true},
			{"extreme0.txt", EndOfLineCRLF, true},
			{"extreme9223372036854775807.txt", EndOfLineCRLF, true},
			{"extreme9223372036854775808.txt", EndOfLineUnset, false},
			{"extreme-9223372036854775809.txt", EndOfLineUnset, false},
			{"extreme01.txt", EndOfLineUnset, false},
			{"extreme-0.txt", EndOfLineUnset, false},

			{"foo15.txt", EndOfLineLF, true},
			{"foo5.txt", EndOfLineUnset, false},
			{"7.txt", EndOfLineCRLF, true},
			{"open15009.txt", EndOfLineLF, true},
		}

		for _, tt := range tests {
			gotEOL, gotMatched := ec.EndOfLineForFile(root, tt.path)
			if gotMatched != tt.wantMatched || gotEOL != tt.wantEOL {
				t.Errorf("%s: got (%v, %v), want (%v, %v)", tt.path, gotEOL, gotMatched, tt.wantEOL, tt.wantMatched)
			}
		}
	})

	t.Run("windows drive-rooted path matches root-anchored rule", func(t *testing.T) {
		if runtime.GOOS != "windows" {
			t.Skip("windows-specific drive-rooted path behavior")
		}

		ec, err := ParseEditorConfig([]byte("[/sample.txt]\nend_of_line = crlf\n"))
		if err != nil {
			t.Fatalf("ParseEditorConfig error: %v", err)
		}

		dir := t.TempDir()
		t.Chdir(dir)
		cwd, err := os.Getwd()
		if err != nil {
			t.Fatalf("os.Getwd: %v", err)
		}

		driveRooted := strings.TrimPrefix(filepath.Join(cwd, "sample.txt"), filepath.VolumeName(cwd))
		if !strings.HasPrefix(driveRooted, `\`) {
			t.Fatalf("expected drive-rooted path, got %q", driveRooted)
		}

		for _, spelling := range []string{"sample.txt", driveRooted} {
			eol, matched := ec.EndOfLineForFile(cwd, spelling)
			if !matched || eol != EndOfLineCRLF {
				t.Errorf("spelling %q: got (%v, %v), want (EndOfLineCRLF, true)", spelling, eol, matched)
			}
		}
	})
}
