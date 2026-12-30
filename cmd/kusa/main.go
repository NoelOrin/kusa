// Command kusa 是 kusa 的入口。
//
// 入口保持零逻辑：解析与业务都在 internal/cli，测试走 Run。
package main

import (
	"os"

	"github.com/NoelOrin/kusa/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
