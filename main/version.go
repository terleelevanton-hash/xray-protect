package main

import (
	"fmt"

	"github.com/xray-protect/xray-protect/core"
	"github.com/xray-protect/xray-protect/main/commands/base"
)

var cmdVersion = &base.Command{
	UsageLine: "{{.Exec}} version",
	Short:     "Show current version of Xray-protect",
	Long: `Version prints the build information for Xray-protect executables.
	`,
	Run: executeVersion,
}

func executeVersion(cmd *base.Command, args []string) {
	printVersion()
}

func printVersion() {
	version := core.VersionStatement()
	for _, s := range version {
		fmt.Println(s)
	}
}
