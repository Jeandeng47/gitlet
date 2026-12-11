package repository

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// An empty commit ID selects HEAD; otherwise use the specified full ID.
func CheckoutFile(root string, commitID string, filename string) error {
	// 1. Check that the repository exists.
	if err := checkInitialized(root); err != nil {
		return err
	}

	// 2. Load the current or specified commit.
	if commitID == "" {
		headID, err := headCommitID(root)
		if err != nil {
			return fmt.Errorf("Failed to read head commit ID: %w", err)
		}
		commitID = headID
	}
	commit, err := loadCommit(root, commitID)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("No commit with that id exists.")
		}
		return fmt.Errorf("Failed to load commit %s: %w", commitID, err)
	}

	// 3. Read the saved contents before changing the working file.
	blobID, exists := commit.Files[filename]
	if !exists {
		return fmt.Errorf("File does not exist in that commit.")
	}
	content, err := loadBlob(root, blobID)
	if err != nil {
		return fmt.Errorf("Failed to load blob: %w", err)
	}

	// 4. Restore only this file; leave the stage and branch references unchanged.
	path := filepath.Join(root, filename)
	if err := os.WriteFile(path, content, 0644); err != nil {
		return fmt.Errorf("Failed to restore file %s: %w", filename, err)
	}

	return nil
}
