//go:build !linux

package cmd

import (
	"testing"
)

func Test_pathCmdDirAlias(t *testing.T) {
	found, _, err := rootCmd.Find([]string{"dir"})
	if err != nil {
		t.Fatalf("rootCmd.Find([dir]) returned error: %v", err)
	}
	if found != pathCmd {
		t.Fatalf("rootCmd.Find([dir]) = %v, want %v", found, pathCmd)
	}
	if !pathCmd.HasAlias("dir") {
		t.Fatalf("pathCmd.HasAlias(\"dir\") = false, want true")
	}
}
