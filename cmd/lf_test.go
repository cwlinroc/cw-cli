package cmd

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"cw/internal/file"
)

func Test_get_lf_index(t *testing.T) {
	tests := []struct {
		name  string
		input []byte
		want  []int
	}{
		{"empty", nil, nil},
		{"no newline", []byte("abc"), nil},
		{"single bare LF", []byte("a\nb"), []int{1}},
		{"CRLF ignored", []byte("a\r\nb"), nil},
		{"bare LF before CRLF", []byte("a\nb\r\nc"), []int{1}},
		{"CRLF before bare LF", []byte("a\r\nb\nc"), []int{4}},
		{"multiple bare LFs", []byte("a\nb\nc"), []int{1, 3}},
		{"leading LF", []byte("\nabc"), []int{0}},
		{"trailing LF", []byte("abc\n"), []int{3}},
		{"UTF-8 multibyte before LF", []byte("\xe4\xb8\xad\n"), []int{3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := get_lf_index(tt.input)
			if len(got) != len(tt.want) {
				t.Fatalf("get_lf_index: got %v, want %v", got, tt.want)
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Errorf("index %d: got %d, want %d", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func Test_get_crlf_index(t *testing.T) {
	tests := []struct {
		name  string
		input []byte
		want  []int
	}{
		{"empty", nil, nil},
		{"no newline", []byte("abc"), nil},
		{"bare LF ignored", []byte("a\nb"), nil},
		{"single CRLF", []byte("a\r\nb"), []int{1}},
		{"lone CR at EOF", []byte("a\r"), nil},
		{"multiple CRLFs", []byte("a\r\nb\r\nc"), []int{1, 4}},
		{"UTF-8 before CRLF", []byte("\xe4\xb8\xad\r\n"), []int{3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := get_crlf_index(tt.input)
			if len(got) != len(tt.want) {
				t.Fatalf("get_crlf_index: got %v, want %v", got, tt.want)
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Errorf("index %d: got %d, want %d", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func Test_lf_to_crlf(t *testing.T) {
	tests := []struct {
		name  string
		input []byte
		want  []byte
	}{
		{"empty", []byte{}, []byte{}},
		{"no LF", []byte("abc"), []byte("abc")},
		{"single LF", []byte("a\nb"), []byte("a\r\nb")},
		{"multiple LFs", []byte("a\nb\nc"), []byte("a\r\nb\r\nc")},
		{"leading LF", []byte("\nabc"), []byte("\r\nabc")},
		{"trailing LF", []byte("abc\n"), []byte("abc\r\n")},
		{"CRLF left unchanged", []byte("a\r\nb"), []byte("a\r\nb")},
		{"mixed CRLF and bare LF", []byte("a\r\nb\nc"), []byte("a\r\nb\r\nc")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := lf_to_crlf(tt.input)
			if !bytes.Equal(got, tt.want) {
				t.Errorf("lf_to_crlf(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func Test_crlf_to_lf(t *testing.T) {
	tests := []struct {
		name  string
		input []byte
		want  []byte
	}{
		{"empty", []byte{}, []byte{}},
		{"no CRLF", []byte("abc"), []byte("abc")},
		{"single CRLF", []byte("a\r\nb"), []byte("a\nb")},
		{"multiple CRLFs", []byte("a\r\nb\r\nc"), []byte("a\nb\nc")},
		{"leading CRLF", []byte("\r\nabc"), []byte("\nabc")},
		{"trailing CRLF", []byte("abc\r\n"), []byte("abc\n")},
		{"bare LF left unchanged", []byte("a\nb"), []byte("a\nb")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := crlf_to_lf(tt.input)
			if !bytes.Equal(got, tt.want) {
				t.Errorf("crlf_to_lf(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func Test_roundtrip_lf_crlf(t *testing.T) {
	inputs := [][]byte{
		[]byte("hello\nworld\n"),
		[]byte("line1\nline2\nline3"),
		[]byte("\xe4\xb8\xad\n\xe6\x96\x87"), // 中\n文
	}
	for _, in := range inputs {
		converted := lf_to_crlf(in)
		back := crlf_to_lf(converted)
		if !bytes.Equal(back, in) {
			t.Errorf("round-trip failed for %q: got %q", in, back)
		}
	}
}

func TestAutoFlagRegistered(t *testing.T) {
	for _, tc := range []struct {
		name string
		flag string
	}{
		{"lf", "auto"},
		{"crlf", "auto"},
	} {
		cmd := lfCmd
		if tc.name == "crlf" {
			cmd = crlfCmd
		}
		f := cmd.Flags().Lookup(tc.flag)
		if f == nil {
			t.Fatalf("%sCmd missing --%s flag", tc.name, tc.flag)
		}
		if f.DefValue != "false" {
			t.Errorf("%sCmd --%s default = %q, want %q", tc.name, tc.flag, f.DefValue, "false")
		}
	}
}

func writeTestFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func TestConvertAllLineEndingsInDir_WithEditorConfig(t *testing.T) {
	const editorConfig = `root = true

[*]
end_of_line = lf

[*.md]
indent_size = 2

[*.{bat,cmd,csproj}]
end_of_line = crlf
`

	for _, defaultEOL := range []file.EndOfLine{file.EndOfLineLF, file.EndOfLineCRLF} {
		name := "default_lf"
		if defaultEOL == file.EndOfLineCRLF {
			name = "default_crlf"
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeTestFile(t, filepath.Join(root, ".editorconfig"), editorConfig)
			writeTestFile(t, filepath.Join(root, "main.go"), "package main\r\n\r\nfunc main() {}\r\n")
			writeTestFile(t, filepath.Join(root, "docs", "readme.md"), "# Title\r\n\r\nBody\r\n")
			writeTestFile(t, filepath.Join(root, "build.bat"), "@echo off\necho hi\n")
			writeTestFile(t, filepath.Join(root, "nested", "app.csproj"), "<Project>\n</Project>\n")

			ec, found, err := file.LoadEditorConfig(root)
			if err != nil || !found {
				t.Fatalf("LoadEditorConfig: found=%v err=%v", found, err)
			}

			if err := convertAllLineEndingsInDir(root, ec, defaultEOL); err != nil {
				t.Fatalf("convertAllLineEndingsInDir: %v", err)
			}

			if got := readTestFile(t, filepath.Join(root, "main.go")); got != "package main\n\nfunc main() {}\n" {
				t.Errorf("main.go = %q", got)
			}
			if got := readTestFile(t, filepath.Join(root, "docs", "readme.md")); got != "# Title\n\nBody\n" {
				t.Errorf("docs/readme.md = %q", got)
			}
			if got := readTestFile(t, filepath.Join(root, "build.bat")); got != "@echo off\r\necho hi\r\n" {
				t.Errorf("build.bat = %q", got)
			}
			if got := readTestFile(t, filepath.Join(root, "nested", "app.csproj")); got != "<Project>\r\n</Project>\r\n" {
				t.Errorf("nested/app.csproj = %q", got)
			}
		})
	}
}

func TestConvertAllLineEndingsInDir_PartialEditorConfig(t *testing.T) {
	const editorConfig = `[*.bat]
end_of_line = crlf
`

	t.Run("fallback to LF", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, ".editorconfig"), editorConfig)
		writeTestFile(t, filepath.Join(root, "main.go"), "package main\r\n")
		writeTestFile(t, filepath.Join(root, "build.bat"), "@echo off\n")

		ec, found, err := file.LoadEditorConfig(root)
		if err != nil || !found {
			t.Fatalf("LoadEditorConfig: found=%v err=%v", found, err)
		}

		if err := convertAllLineEndingsInDir(root, ec, file.EndOfLineLF); err != nil {
			t.Fatalf("convertAllLineEndingsInDir: %v", err)
		}

		if got := readTestFile(t, filepath.Join(root, "main.go")); got != "package main\n" {
			t.Errorf("main.go = %q", got)
		}
		if got := readTestFile(t, filepath.Join(root, "build.bat")); got != "@echo off\r\n" {
			t.Errorf("build.bat = %q", got)
		}
	})

	t.Run("fallback to CRLF", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, ".editorconfig"), editorConfig)
		writeTestFile(t, filepath.Join(root, "main.go"), "package main\n")
		writeTestFile(t, filepath.Join(root, "build.bat"), "@echo off\n")

		ec, found, err := file.LoadEditorConfig(root)
		if err != nil || !found {
			t.Fatalf("LoadEditorConfig: found=%v err=%v", found, err)
		}

		if err := convertAllLineEndingsInDir(root, ec, file.EndOfLineCRLF); err != nil {
			t.Fatalf("convertAllLineEndingsInDir: %v", err)
		}

		if got := readTestFile(t, filepath.Join(root, "main.go")); got != "package main\r\n" {
			t.Errorf("main.go = %q", got)
		}
		if got := readTestFile(t, filepath.Join(root, "build.bat")); got != "@echo off\r\n" {
			t.Errorf("build.bat = %q", got)
		}
	})
}

func TestConvertAllLineEndingsInDir_UnsetLeavesUntouched(t *testing.T) {
	const editorConfig = `[*]
end_of_line = lf

[*.txt]
end_of_line = unset
`
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, ".editorconfig"), editorConfig)
	writeTestFile(t, filepath.Join(root, "main.go"), "a\r\nb\r\n")
	writeTestFile(t, filepath.Join(root, "mixed.txt"), "a\r\nb\nc\r\n")

	ec, found, err := file.LoadEditorConfig(root)
	if err != nil || !found {
		t.Fatalf("LoadEditorConfig: found=%v err=%v", found, err)
	}

	if err := convertAllLineEndingsInDir(root, ec, file.EndOfLineLF); err != nil {
		t.Fatalf("convertAllLineEndingsInDir: %v", err)
	}

	if got := readTestFile(t, filepath.Join(root, "main.go")); got != "a\nb\n" {
		t.Errorf("main.go = %q", got)
	}
	if got := readTestFile(t, filepath.Join(root, "mixed.txt")); got != "a\r\nb\nc\r\n" {
		t.Errorf("mixed.txt = %q, want untouched", got)
	}
}

func TestConvertAllLineEndingsInDir_FallbackWithoutEditorConfig(t *testing.T) {
	t.Run("lf fallback", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "main.go"), "a\r\nb\r\n")
		writeTestFile(t, filepath.Join(root, "build.bat"), "a\r\nb\r\n")

		ec, found, err := file.LoadEditorConfig(root)
		if err != nil {
			t.Fatalf("LoadEditorConfig: %v", err)
		}
		if found || ec != nil {
			t.Fatalf("expected no .editorconfig, got found=%v ec=%v", found, ec)
		}

		if err := convertAllLineEndingsInDir(root, ec, file.EndOfLineLF); err != nil {
			t.Fatalf("convertAllLineEndingsInDir: %v", err)
		}

		if got := readTestFile(t, filepath.Join(root, "main.go")); got != "a\nb\n" {
			t.Errorf("main.go = %q", got)
		}
		if got := readTestFile(t, filepath.Join(root, "build.bat")); got != "a\nb\n" {
			t.Errorf("build.bat = %q", got)
		}
	})

	t.Run("crlf fallback", func(t *testing.T) {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "main.go"), "a\nb\n")
		writeTestFile(t, filepath.Join(root, "build.bat"), "a\nb\n")

		ec, found, err := file.LoadEditorConfig(root)
		if err != nil {
			t.Fatalf("LoadEditorConfig: %v", err)
		}
		if found || ec != nil {
			t.Fatalf("expected no .editorconfig, got found=%v ec=%v", found, ec)
		}

		if err := convertAllLineEndingsInDir(root, ec, file.EndOfLineCRLF); err != nil {
			t.Fatalf("convertAllLineEndingsInDir: %v", err)
		}

		if got := readTestFile(t, filepath.Join(root, "main.go")); got != "a\r\nb\r\n" {
			t.Errorf("main.go = %q", got)
		}
		if got := readTestFile(t, filepath.Join(root, "build.bat")); got != "a\r\nb\r\n" {
			t.Errorf("build.bat = %q", got)
		}
	})
}

func TestSingleFileAutoCmdRun(t *testing.T) {
	resetFlags := func(t *testing.T) {
		t.Helper()
		t.Cleanup(func() {
			_ = lfCmd.Flags().Set("all", "false")
			_ = lfCmd.Flags().Set("auto", "false")
			_ = crlfCmd.Flags().Set("all", "false")
			_ = crlfCmd.Flags().Set("auto", "false")
		})
	}

	t.Run("with .editorconfig", func(t *testing.T) {
		resetFlags(t)
		dir := t.TempDir()
		t.Chdir(dir)

		writeTestFile(t, filepath.Join(dir, ".editorconfig"), "[*]\nend_of_line = lf\n[*.bat]\nend_of_line = crlf\n")
		writeTestFile(t, filepath.Join(dir, "build.bat"), "echo 1\n")
		writeTestFile(t, filepath.Join(dir, "main.go"), "package main\r\n")

		if err := lfCmd.Flags().Set("auto", "true"); err != nil {
			t.Fatal(err)
		}
		if err := lfCmdRun(lfCmd, []string{"build.bat"}); err != nil {
			t.Fatalf("lfCmdRun: %v", err)
		}
		if got := readTestFile(t, filepath.Join(dir, "build.bat")); got != "echo 1\r\n" {
			t.Errorf("build.bat = %q, want CRLF", got)
		}

		if err := crlfCmd.Flags().Set("auto", "true"); err != nil {
			t.Fatal(err)
		}
		if err := crlfCmdRun(crlfCmd, []string{"main.go"}); err != nil {
			t.Fatalf("crlfCmdRun: %v", err)
		}
		if got := readTestFile(t, filepath.Join(dir, "main.go")); got != "package main\n" {
			t.Errorf("main.go = %q, want LF", got)
		}
	})

	t.Run("without .editorconfig falls back", func(t *testing.T) {
		resetFlags(t)
		dir := t.TempDir()
		t.Chdir(dir)

		writeTestFile(t, filepath.Join(dir, "main.go"), "package main\n")
		writeTestFile(t, filepath.Join(dir, "build.bat"), "echo 1\r\n")

		if err := crlfCmd.Flags().Set("auto", "true"); err != nil {
			t.Fatal(err)
		}
		if err := crlfCmdRun(crlfCmd, []string{"main.go"}); err != nil {
			t.Fatalf("crlfCmdRun: %v", err)
		}
		if got := readTestFile(t, filepath.Join(dir, "main.go")); got != "package main\r\n" {
			t.Errorf("main.go = %q, want CRLF", got)
		}

		if err := lfCmd.Flags().Set("auto", "true"); err != nil {
			t.Fatal(err)
		}
		if err := lfCmdRun(lfCmd, []string{"build.bat"}); err != nil {
			t.Fatalf("lfCmdRun: %v", err)
		}
		if got := readTestFile(t, filepath.Join(dir, "build.bat")); got != "echo 1\n" {
			t.Errorf("build.bat = %q, want LF", got)
		}
	})

	t.Run("windows drive-rooted path matches root-anchored rule", func(t *testing.T) {
		if runtime.GOOS != "windows" {
			t.Skip("windows-specific drive-rooted path behavior")
		}

		resetFlags(t)
		dir := t.TempDir()
		t.Chdir(dir)
		cwd, err := os.Getwd()
		if err != nil {
			t.Fatalf("os.Getwd: %v", err)
		}

		writeTestFile(t, filepath.Join(dir, ".editorconfig"), "[/sample.txt]\nend_of_line = crlf\n")
		driveRooted := strings.TrimPrefix(filepath.Join(cwd, "sample.txt"), filepath.VolumeName(cwd))
		if !strings.HasPrefix(driveRooted, `\`) {
			t.Fatalf("expected drive-rooted path, got %q", driveRooted)
		}

		if err := lfCmd.Flags().Set("auto", "true"); err != nil {
			t.Fatal(err)
		}

		for _, spelling := range []string{"sample.txt", driveRooted} {
			writeTestFile(t, filepath.Join(dir, "sample.txt"), "hello\nworld\n")
			if err := lfCmdRun(lfCmd, []string{spelling}); err != nil {
				t.Fatalf("lfCmdRun(%q): %v", spelling, err)
			}
			if got := readTestFile(t, filepath.Join(dir, "sample.txt")); got != "hello\r\nworld\r\n" {
				t.Errorf("spelling %q: sample.txt = %q, want CRLF", spelling, got)
			}
		}
	})
}

func TestUnsupportedEndOfLineCR(t *testing.T) {
	t.Run("single file returns error and leaves file unchanged", func(t *testing.T) {
		dir := t.TempDir()
		t.Chdir(dir)
		t.Cleanup(func() {
			_ = lfCmd.Flags().Set("all", "false")
			_ = lfCmd.Flags().Set("auto", "false")
		})

		writeTestFile(t, filepath.Join(dir, ".editorconfig"), "[mac.txt]\nend_of_line = cr\n")
		writeTestFile(t, filepath.Join(dir, "mac.txt"), "a\r\nb\nc\r")

		if err := lfCmd.Flags().Set("auto", "true"); err != nil {
			t.Fatal(err)
		}
		err := lfCmdRun(lfCmd, []string{"mac.txt"})
		if err == nil {
			t.Fatal("expected error for end_of_line = cr, got nil")
		}
		var unsupportedErr *unsupportedEndOfLineError
		if !errors.As(err, &unsupportedErr) {
			t.Fatalf("expected unsupportedEndOfLineError, got %T: %v", err, err)
		}
		if !strings.Contains(err.Error(), "mac.txt") || !strings.Contains(err.Error(), "cr") {
			t.Errorf("unexpected error message: %q", err.Error())
		}
		if got := readTestFile(t, filepath.Join(dir, "mac.txt")); got != "a\r\nb\nc\r" {
			t.Errorf("mac.txt modified: %q", got)
		}
	})

	t.Run("batch stops on cr and leaves cr and subsequent files unchanged", func(t *testing.T) {
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, ".editorconfig"), "[*]\nend_of_line = lf\n[b_cr.txt]\nend_of_line = cr\n")
		writeTestFile(t, filepath.Join(dir, "a_first.txt"), "one\r\ntwo\r\n")
		writeTestFile(t, filepath.Join(dir, "b_cr.txt"), "three\r\nfour\r\n")
		writeTestFile(t, filepath.Join(dir, "c_after.txt"), "five\r\nsix\r\n")

		ec, found, err := file.LoadEditorConfig(dir)
		if err != nil || !found {
			t.Fatalf("LoadEditorConfig: found=%v err=%v", found, err)
		}

		err = convertAllLineEndingsInDir(dir, ec, file.EndOfLineLF)
		if err == nil {
			t.Fatal("expected error for end_of_line = cr, got nil")
		}
		var unsupportedErr *unsupportedEndOfLineError
		if !errors.As(err, &unsupportedErr) {
			t.Fatalf("expected unsupportedEndOfLineError, got %T: %v", err, err)
		}

		if got := readTestFile(t, filepath.Join(dir, "a_first.txt")); got != "one\ntwo\n" {
			t.Errorf("a_first.txt = %q, want LF", got)
		}
		if got := readTestFile(t, filepath.Join(dir, "b_cr.txt")); got != "three\r\nfour\r\n" {
			t.Errorf("b_cr.txt = %q, want unchanged", got)
		}
		if got := readTestFile(t, filepath.Join(dir, "c_after.txt")); got != "five\r\nsix\r\n" {
			t.Errorf("c_after.txt = %q, want unchanged", got)
		}
	})
}

func TestCLIUnsupportedCRAndUnsetExitCodes(t *testing.T) {
	binName := "cw-test"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	binPath := filepath.Join(t.TempDir(), binName)
	buildCmd := exec.Command("go", "build", "-buildvcs=false", "-o", binPath, "..")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, out)
	}

	t.Run("single file cr exits 1 with warning", func(t *testing.T) {
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, ".editorconfig"), "[mac.txt]\nend_of_line = cr\n")
		writeTestFile(t, filepath.Join(dir, "mac.txt"), "a\r\nb\nc\r")

		cmd := exec.Command(binPath, "lf", "--auto", "mac.txt")
		cmd.Dir = dir
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr

		err := cmd.Run()
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
			t.Fatalf("expected exit code 1, got err=%v (stdout=%q, stderr=%q)", err, stdout.String(), stderr.String())
		}
		if !strings.Contains(stderr.String(), "mac.txt") || !strings.Contains(stderr.String(), "cr") {
			t.Errorf("stderr %q missing file name or cr", stderr.String())
		}
		if got := readTestFile(t, filepath.Join(dir, "mac.txt")); got != "a\r\nb\nc\r" {
			t.Errorf("mac.txt modified: %q", got)
		}
	})

	t.Run("batch cr exits 1 and stops before subsequent files", func(t *testing.T) {
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, ".editorconfig"), "[*]\nend_of_line = lf\n[b_cr.txt]\nend_of_line = cr\n")
		writeTestFile(t, filepath.Join(dir, "a_first.txt"), "one\r\ntwo\r\n")
		writeTestFile(t, filepath.Join(dir, "b_cr.txt"), "three\r\nfour\r\n")
		writeTestFile(t, filepath.Join(dir, "c_after.txt"), "five\r\nsix\r\n")

		cmd := exec.Command(binPath, "lf", "-a", "--auto")
		cmd.Dir = dir
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr

		err := cmd.Run()
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
			t.Fatalf("expected exit code 1, got err=%v (stdout=%q, stderr=%q)", err, stdout.String(), stderr.String())
		}
		if !strings.Contains(stderr.String(), "b_cr.txt") || !strings.Contains(stderr.String(), "cr") {
			t.Errorf("stderr %q missing file name or cr", stderr.String())
		}
		if got := readTestFile(t, filepath.Join(dir, "a_first.txt")); got != "one\ntwo\n" {
			t.Errorf("a_first.txt = %q, want LF", got)
		}
		if got := readTestFile(t, filepath.Join(dir, "b_cr.txt")); got != "three\r\nfour\r\n" {
			t.Errorf("b_cr.txt = %q, want unchanged", got)
		}
		if got := readTestFile(t, filepath.Join(dir, "c_after.txt")); got != "five\r\nsix\r\n" {
			t.Errorf("c_after.txt = %q, want unchanged", got)
		}
	})

	t.Run("unset exits 0 with no warning and leaves file untouched", func(t *testing.T) {
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, ".editorconfig"), "[mixed.txt]\nend_of_line = unset\n")
		writeTestFile(t, filepath.Join(dir, "mixed.txt"), "a\r\nb\nc\r\n")

		cmd := exec.Command(binPath, "lf", "--auto", "mixed.txt")
		cmd.Dir = dir
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr

		if err := cmd.Run(); err != nil {
			t.Fatalf("expected exit 0, got %v (stdout=%q, stderr=%q)", err, stdout.String(), stderr.String())
		}
		if stderr.Len() != 0 {
			t.Errorf("unexpected stderr: %q", stderr.String())
		}
		if got := readTestFile(t, filepath.Join(dir, "mixed.txt")); got != "a\r\nb\nc\r\n" {
			t.Errorf("mixed.txt = %q, want untouched", got)
		}
	})
}
