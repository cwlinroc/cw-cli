package template

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateGitattributes(t *testing.T) {
	dir := t.TempDir()

	if err := GenerateGitattributes(dir); err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(filepath.Join(dir, ".gitattributes"))
	if err != nil {
		t.Fatal(".gitattributes was not created:", err)
	}
	if string(content) != gitattributesTemplate {
		t.Errorf("got %q, want %q", content, gitattributesTemplate)
	}
}
