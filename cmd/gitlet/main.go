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
			fmt.Println("Incorrect operands.")
			return
		}
		if err := repository.Init(rootPath); err != nil {
			fmt.Println(err)
			return
		}
	case "add":
		if len(args) != 2 {
			fmt.Println("Incorrect operands.")
			return
		}
		fileName := args[1]
		if err := repository.Add(rootPath, fileName); err != nil {
			fmt.Println(err)
			return
		}
	case "commit":
		if len(args) == 1 {
			fmt.Println("Please enter a commit message.")
			return
		}
		if len(args) != 2 {
			fmt.Println("Incorrect operands.")
			return
		}
		message := args[1]
		if _, err := repository.CreateCommit(rootPath, message); err != nil {
			fmt.Println(err)
			return
		}

	case "log":
		if len(args) != 1 {
			fmt.Println("Incorrect operands.")
			return
		}
		output, err := repository.Log(rootPath)
		if err != nil {
			fmt.Println(err)
			return
		}
		fmt.Print(output)

	default:
		fmt.Println("No command with that name exists.")
	}
}
