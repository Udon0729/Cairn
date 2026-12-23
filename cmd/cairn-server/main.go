package main

import (
	"os"
	"syscall"

	"github.com/Udon0729/Cairn/internal/server"
)

func main() {
	syscall.Umask(0077)
	server.Run(os.Args[1:])
}
