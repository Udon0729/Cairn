package main

import (
	"fmt"
	"os"
	"syscall"

	"github.com/Udon0729/Cairn/internal/mcp"
)

func main() {
	syscall.Umask(0077)
	defer func() {
		if e := recover(); e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
	}()
	mcp.Run(os.Args[0], os.Args[1:])
}
