package cmd

import (
	"bytes"
	"fmt"
	"os"

	"cw/internal/file"

	"github.com/charmbracelet/huh/spinner"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(tabCmd)

	tabCmd.Flags().BoolP("all", "a", false, "Change all hard tabs to 2 spaces in all files in the current directory")
}

var tabCmd = &cobra.Command{
	Use:   "tab",
	Short: "change all hard tabs to 2 spaces",
	Long:  `change all hard tabs to 2 spaces. For example: cw tab -a`,
	Args:  cobra.RangeArgs(0, 1),
	Run:   tabCmdRun,
}

func tabCmdRun(cmd *cobra.Command, args []string) {
	all, err := cmd.Flags().GetBool("all")
	if err != nil {
		fmt.Println("Error getting all flag: ", err)
		return
	}

	if len(args) == 0 && !all {
		fmt.Println("Please provide a file path")
		return
	}

	if all {
		root, err := os.Getwd()
		if err != nil {
			fmt.Println(err)
			return
		}

		err = spinner.New().
			Title("Converting all hard tabs to 2 spaces").
			Action(func() {
				if err := convertAllTabsInDir(root); err != nil {
					fmt.Println(err)
				}
			}).
			Run()
		if err != nil {
			fmt.Println("Error running spinner: ", err)
		}

		return
	}

	path := args[0]

	err = fileTabToSpaces(path)
	if err != nil {
		fmt.Println("Error converting tabs: ", err)
		return
	}
}

func convertAllTabsInDir(root string) error {
	files, err := file.GetAllProgramFilesInDir(root)
	if err != nil {
		return err
	}

	for _, file := range files {
		if err := fileTabToSpaces(file); err != nil {
			return err
		}
	}

	return nil
}

func fileTabToSpaces(file string) error {
	source, err := os.ReadFile(file)
	if err != nil {
		return err
	}

	converted := tabsToTwoSpaces(source)
	if bytes.Equal(converted, source) {
		return nil
	}

	return os.WriteFile(file, converted, 0o644)
}

func tabsToTwoSpaces(source []byte) []byte {
	return bytes.ReplaceAll(source, []byte("\t"), []byte("  "))
}
