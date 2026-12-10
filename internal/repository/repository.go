package repository

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// checkInitialized verifies that the repository directory exists.
func checkInitialized(root string) error {
	info, err := os.Stat(filepath.Join(root, ".gitlet"))
	if errors.Is(err, os.ErrNotExist) {
		return errors.New("Not in an initialized Gitlet directory.")
	}
	if err != nil {
		return fmt.Errorf("check repository: %w", err)
	}
	if !info.IsDir() {
		return errors.New("Not in an initialized Gitlet directory.")
	}
	return nil
}

// Read HEAD to retrieve current branch
func currentBranch(root string) (string, error) {
	headPath := filepath.Join(root, ".gitlet", "HEAD")
	head, err := os.ReadFile(headPath)
	if err != nil {
		return "", fmt.Errorf("Failed to read HEAD: %w", err)
	}
	return string(head), nil
}

// Read commit ID of current HEAD
func headCommitID(root string) (string, error) {
	branch, err := currentBranch(root)
	if err != nil {
		return "", fmt.Errorf("Failed to get current branch: %w", err)
	}
	filePath := filepath.Join(root, ".gitlet", "refs", "heads", branch)
	commitID, err := os.ReadFile(filePath)
	if err != nil {
		return "", fmt.Errorf("Failed to read commit ID: %w", err)
	}
	return string(commitID), nil
}

// Read commit of current HEAD
func headCommit(root string) (*Commit, error) {
	commitID, err := headCommitID(root)
	if err != nil {
		return nil, fmt.Errorf("Failed to get commit ID: %w", err)
	}

	return loadCommit(root, commitID)
}
