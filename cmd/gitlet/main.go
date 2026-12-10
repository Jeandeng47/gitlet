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
	rootPath, err := os.Getwd()
	if err != nil {
		fmt.Printf("Get current directory: %v\n", err)
		return
	}
	switch cmd {
	case "init":
		if len(args) != 1 {
			fmt.Println("INIT: Incorrect operands.")
			return
		}
		if err := repository.Init(rootPath); err != nil {
			fmt.Println(err)
			return
		}
	case "add":
		if len(args) != 2 {
			fmt.Println("ADD: Incorrect operands.")
			return
		}
		fileName := args[1]
		if err := repository.Add(rootPath, fileName); err != nil {
			fmt.Println(err)
			return
		}
	case "commit":
		fmt.Println("The commit command is not implemented yet.")

	default:
		fmt.Println("No command with that name exists.")
	}
}
