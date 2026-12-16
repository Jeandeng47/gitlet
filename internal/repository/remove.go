package repository

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func Remove(root string, filename string) error {
	// 1. Check existence of repo
	if err := checkInitialized(root); err != nil {
		return err
	}

	// 2. Load current stage and commit
	currentCommit, err := headCommit(root)
	if err != nil {
		return fmt.Errorf("Failed to load current commit: %w", err)
	}

	stage, err := loadStage(root)
	if err != nil {
		return fmt.Errorf("Failed to load stage: %w", err)
	}

	// 3.
	// Tracked: file exists in HEAD's Files
	// Staged: file exists in stage.Additions
	// a. If tracked:
	// 	a1. If staged: rm from Additions, add to Removals; rm working file
	// 	a2. If not staged: add to Removals; rm working file
	// b. If not tracked:
	// 	b1. If staged: rm from Additions; keep the working file!
	// 	b2. If not staged: nothing to rm
	_, tracked := currentCommit.Files[filename]
	_, staged := stage.Additions[filename]

	if !staged && !tracked {
		return fmt.Errorf("No reason to remove the file.")
	}

	if tracked {
		filePath := filepath.Join(root, filename)
		// If file to remove does not exist, can still modify stage.Removals
		if err := os.Remove(filePath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("Failed to remove the file: %w", err)
		}
		stage.Removals[filename] = true
	}

	if staged {
		delete(stage.Additions, filename)
	}

	if err := saveStage(root, stage); err != nil {
		return fmt.Errorf("Failed to save stage: %w", err)
	}
	return nil
}
