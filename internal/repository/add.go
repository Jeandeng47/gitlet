package repository

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func Add(root string, fileName string) error {
	// 1. Check if repo is initialized
	gitDir := filepath.Join(root, ".gitlet")
	info, err := os.Stat(gitDir)
	if errors.Is(err, os.ErrNotExist) {
		return errors.New("Not in an initialized Gitlet directory.")
	}
	if err != nil {
		return fmt.Errorf("check repository: %w", err)
	}
	if !info.IsDir() {
		return errors.New("Not in an initialized Gitlet directory.")
	}

	// 2. Read current commit and stage
	currentCommit, err := headCommit(root)
	if err != nil {
		return fmt.Errorf("read head commit: %w", err)
	}
	stage, err := loadStage(root)
	if err != nil {
		return fmt.Errorf("load stage: %w", err)
	}

	// 3. Read the working file
	filePath := filepath.Join(root, fileName)
	fileContent, err := os.ReadFile(filePath)
	if errors.Is(err, os.ErrNotExist) {
		return errors.New("File does not exist.")
	}
	if err != nil {
		return fmt.Errorf("read file %q: %w", fileName, err)
	}

	// 4. Save a snapshot of the file's current content
	blobID, err := saveBlob(root, fileContent)
	if err != nil {
		return fmt.Errorf("save blob: %w", err)
	}

	// 5. Compare the snapshot with current commit
	// a. if tracked:
	// a1. ids equal: no changes in content, nothing should add to stage
	// a2. ids non-equal: changes in content, update entry in stage
	// b. if no tracked: new files, add entry to stage
	committedBlobID, tracked := currentCommit.Files[fileName]
	if tracked && committedBlobID == blobID {
		delete(stage.Additions, fileName)
	} else {
		stage.Additions[fileName] = blobID
	}

	// 6. Cancel any staged removal
	delete(stage.Removals, fileName)

	// 7. Save the current stage
	if err := saveStage(root, stage); err != nil {
		return fmt.Errorf("save stage: %w", err)
	}
	return nil
}
