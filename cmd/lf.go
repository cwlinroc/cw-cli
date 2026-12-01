/*
Copyright © 2024 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"cw/internal/file"

	"github.com/charmbracelet/huh/spinner"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(lfCmd)
	rootCmd.AddCommand(crlfCmd)

	lfCmd.Flags().BoolP("all", "a", false, "Change all files in the current directory to LF")
	crlfCmd.Flags().BoolP("all", "a", false, "Change all files in the current directory to CRLF")

	lfCmd.Flags().Bool("auto", false, "Use end_of_line rules from .editorconfig in the current directory if present")
	crlfCmd.Flags().Bool("auto", false, "Use end_of_line rules from .editorconfig in the current directory if present")
}

var lfCmd = &cobra.Command{
	Use:          "lf",
	Short:        "change all files change line endings to LF",
	Long:         `change all files change line endings to LF. For example: cw lf`,
	Args:         cobra.RangeArgs(0, 1),
	SilenceUsage: true,
	RunE:         lfCmdRun,
}

var crlfCmd = &cobra.Command{
	Use:          "crlf",
	Short:        "change all files change line endings to CRLF",
	Long:         `change all files change line endings to CRLF. For example: cw crlf`,
	Args:         cobra.RangeArgs(0, 1),
	SilenceUsage: true,
	RunE:         crlfCmdRun,
}

//------------------------------------------------------------

func lfCmdRun(cmd *cobra.Command, args []string) error {
	return runLineEndingCmd(cmd, args, file.EndOfLineLF)
}

func crlfCmdRun(cmd *cobra.Command, args []string) error {
	return runLineEndingCmd(cmd, args, file.EndOfLineCRLF)
}

type unsupportedEndOfLineError struct {
	path  string
	value string
}

func (e *unsupportedEndOfLineError) Error() string {
	return fmt.Sprintf("warning: %s resolves to unsupported end_of_line=%s; stopping conversion", e.path, e.value)
}

func displayPathForWarning(root, path string) string {
	if rel, err := filepath.Rel(root, path); err == nil && rel != ".." && !filepath.IsAbs(rel) {
		slashed := filepath.ToSlash(rel)
		if !hasParentPrefix(slashed) {
			return slashed
		}
	}
	return path
}

func hasParentPrefix(slashed string) bool {
	return len(slashed) >= 3 && slashed[:3] == "../"
}

func runLineEndingCmd(cmd *cobra.Command, args []string, defaultEOL file.EndOfLine) error {
	all, err := cmd.Flags().GetBool("all")
	if err != nil {
		fmt.Println("Error getting all flag: ", err)
		return nil
	}

	auto, err := cmd.Flags().GetBool("auto")
	if err != nil {
		fmt.Println("Error getting auto flag: ", err)
		return nil
	}

	if len(args) == 0 && !all {
		fmt.Println("Please provide a file path")
		return nil
	}

	root, err := os.Getwd()
	if err != nil {
		fmt.Println(err)
		return nil
	}

	var ec *file.EditorConfig
	if auto {
		loaded, found, err := file.LoadEditorConfig(root)
		if err != nil {
			fmt.Println("Error reading .editorconfig: ", err)
			return nil
		}
		if found {
			ec = loaded
		}
	}

	if all {
		title := "Converting all files to CRLF"
		if ec != nil {
			title = "Converting all files using .editorconfig"
		} else if defaultEOL == file.EndOfLineLF {
			title = "Converting all files to LF"
		}

		err = spinner.New().
			Title(title).
			ActionWithErr(func(context.Context) error {
				return convertAllLineEndingsInDir(root, ec, defaultEOL)
			}).
			Run()
		if err != nil {
			var unsupportedErr *unsupportedEndOfLineError
			if errors.As(err, &unsupportedErr) {
				return err
			}
			fmt.Println(err)
		}

		return nil
	}

	path, err := filepath.Abs(args[0])
	if err != nil {
		fmt.Println("Error resolving path: ", err)
		return nil
	}

	err = convertFileLineEnding(root, path, ec, defaultEOL)
	if err != nil {
		var unsupportedErr *unsupportedEndOfLineError
		if errors.As(err, &unsupportedErr) {
			return err
		}
		fmt.Println("Error converting encoding: ", err)
		return nil
	}

	return nil
}

func resolveLineEnding(root, path string, ec *file.EditorConfig, defaultEOL file.EndOfLine) file.EndOfLine {
	if ec != nil {
		if eol, matched := ec.EndOfLineForFile(root, path); matched {
			return eol
		}
	}

	return defaultEOL
}

func convertFileLineEnding(root, path string, ec *file.EditorConfig, defaultEOL file.EndOfLine) error {
	switch resolveLineEnding(root, path, ec, defaultEOL) {
	case file.EndOfLineLF:
		return fileToLf(path)
	case file.EndOfLineCRLF:
		return fileToCrlf(path)
	case file.EndOfLineCR:
		return &unsupportedEndOfLineError{
			path:  displayPathForWarning(root, path),
			value: "cr",
		}
	case file.EndOfLineUnset:
		return nil
	default:
		return nil
	}
}

func convertAllLineEndingsInDir(root string, ec *file.EditorConfig, defaultEOL file.EndOfLine) error {
	files, err := file.GetAllProgramFilesInDir(root)
	if err != nil {
		return err
	}

	for _, f := range files {
		if err := convertFileLineEnding(root, f, ec, defaultEOL); err != nil {
			return err
		}
	}

	return nil
}

func fileToLf(file string) error {
	source, err := os.ReadFile(file)
	if err != nil {
		return err
	}

	source = crlf_to_lf(source)
	err = os.WriteFile(file, source, 0o644)
	if err != nil {
		return err
	}

	return nil
}

func fileToCrlf(file string) error {
	source, err := os.ReadFile(file)
	if err != nil {
		return err
	}

	source = lf_to_crlf(source)
	err = os.WriteFile(file, source, 0o644)
	if err != nil {
		return err
	}

	return nil
}

//------------------------------------------------------------

func lf_to_crlf(source []byte) []byte {
	lfIndex := get_lf_index(source)

	if len(lfIndex) == 0 {
		return source
	}

	sourceLen := len(source)
	indexLen := len(lfIndex)

	newLen := sourceLen + indexLen

	newSource := make([]byte, newLen)

	for i := 0; i < indexLen; i++ {
		if i == 0 {
			copy(newSource, source[:lfIndex[i]])
		} else {
			copy(newSource[lfIndex[i-1]+i+1:], source[lfIndex[i-1]+1:lfIndex[i]])
		}

		newSource[lfIndex[i]+i] = '\r'
		newSource[lfIndex[i]+i+1] = '\n'
	}

	copy(newSource[lfIndex[indexLen-1]+indexLen+1:], source[lfIndex[indexLen-1]+1:])

	return newSource
}

func crlf_to_lf(source []byte) []byte {
	crlfIndex := get_crlf_index(source)

	if len(crlfIndex) == 0 {
		return source
	}

	sourceLen := len(source)
	indexLen := len(crlfIndex)

	newLen := sourceLen - indexLen

	newSource := make([]byte, newLen)

	for i := 0; i < indexLen; i++ {
		if i == 0 {
			copy(newSource, source[:crlfIndex[i]])
		} else {
			copy(newSource[crlfIndex[i-1]-i+2:], source[crlfIndex[i-1]+2:crlfIndex[i]])
		}

		newSource[crlfIndex[i]-i] = '\n'
	}

	copy(newSource[crlfIndex[indexLen-1]-indexLen+2:], source[crlfIndex[indexLen-1]+2:])

	return newSource
}

func get_lf_index(source []byte) []int {
	sourceLen := len(source)

	if sourceLen == 0 {
		return nil
	}

	lfIndex := make([]int, 0, 10)

	cr := false

	for i := range sourceLen {
		if source[i] == '\r' {
			cr = true
			continue
		}

		if source[i] == '\n' && !cr {
			lfIndex = append(lfIndex, i)
		}

		cr = false
	}

	return lfIndex
}

func get_crlf_index(source []byte) []int {
	sourceLen := len(source)

	if sourceLen == 0 {
		return nil
	}

	crlfIndex := make([]int, 0, 10)

	for i := 0; i < sourceLen; i++ {
		if source[i] == '\r' {
			if i+1 < sourceLen && source[i+1] == '\n' {
				crlfIndex = append(crlfIndex, i)
				i++
			}
		}
	}

	return crlfIndex
}
