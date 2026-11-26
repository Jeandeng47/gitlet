package main

import (
	"fmt"
	"os"

	"gitlet/internal/repository"
)

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		fmt.Println("Please enter a command.")
		return
	}
	cmd := args[0]
	switch cmd {
	case "init":
		if len(args) != 1 {
			fmt.Println("Incorrect operands.")
			return
		}

		rootPath, err := os.Getwd()
		if err != nil {
			fmt.Printf("Get current directory: %v\n", err)
			return
		}

		if err := repository.Init(rootPath); err != nil {
			fmt.Println(err)
			return
		}

	default:
		fmt.Println("No command with that name exists.")
	}
}
