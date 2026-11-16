package file

import (
	"os"
	"path/filepath"
)

// GetAllProgramFiles returns all recognized text/source files under the current working directory.
func GetAllProgramFiles() ([]string, error) {
	root, err := os.Getwd()
	if err != nil {
		return nil, err
	}

	return GetAllProgramFilesInDir(root)
}

// GetAllProgramFilesInDir returns all recognized text/source files under root, skipping build/VCS directories.
func GetAllProgramFilesInDir(root string) ([]string, error) {
	var files []string

	skippedDirs := [...]string{
		".git", ".vscode", "node_modules", "bin", "obj",
		"packages", "dist", "build", "out", "target",
		"__pycache__", ".idea", ".vs", ".nuxt",
	}

	txtFileExtensions := [...]string{
		".py", ".cs", ".go", ".java", ".js", ".ts",
		".cshtml", ".razor", ".csproj", ".sln",
		".html", ".css", ".json", ".xml", ".yaml",
		".yml", ".md", ".txt", ".sh", ".bat", ".cmd",
		".gitignore", ".dockerignore", ".editorconfig",
		".vue", ".php", ".rb", ".cpp", ".h", ".hpp",
		".jsx", ".tsx", ".sql", ".swift", ".svelte",
		".mod", ".sum",
	}

	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if info.IsDir() {
			for _, dir := range skippedDirs {
				if dir == info.Name() {
					return filepath.SkipDir
				}
			}

			return nil
		}

		fileExt := filepath.Ext(path)
		isProgramFile := false

		for _, ext := range txtFileExtensions {
			if ext == fileExt {
				isProgramFile = true
				break
			}
		}

		if !isProgramFile {
			return nil
		}

		files = append(files, path)

		return nil
	})

	return files, err
}
