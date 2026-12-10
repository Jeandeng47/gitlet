package repository

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type Commit struct {
	Timestamp time.Time         `json:"timestamp"`
	Author    string            `json:"author"`
	Message   string            `json:"message"`
	Files     map[string]string `json:"files"`
	Parent    string            `json:"parent"`
}

func saveCommit(root string, commit *Commit) (string, error) {
	if commit == nil {
		return "", fmt.Errorf("Commit is nil")
	}

	encoded, err := json.Marshal(commit)
	if err != nil {
		return "", fmt.Errorf("Failed to encode commit: %w", err)
	}
	hashed := sha1.Sum(encoded)
	commitRef := hex.EncodeToString(hashed[:])

	filePath := filepath.Join(root, ".gitlet", "commits", commitRef)
	err = os.WriteFile(filePath, encoded, 0644) // datafile not executable
	if err != nil {
		return "", fmt.Errorf("Failed to write commit file: %w", err)
	}
	return commitRef, nil
}

func loadCommit(root string, commitRef string) (*Commit, error) {
	filePath := filepath.Join(root, ".gitlet", "commits", commitRef)

	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("Failed to read commit file: %w", err)
	}

	var commit Commit
	err = json.Unmarshal(data, &commit)
	if err != nil {
		return nil, fmt.Errorf("Failed to decode commit: %w", err)
	}
	return &commit, nil
}

func CreateCommit(root string, message string) (string, error) {
	// 1. Check repo exists
	if err := checkInitialized(root); err != nil {
		return "", err
	}

	if message == "" {
		return "", fmt.Errorf("Please enter a commit message.")
	}

	// 2. Load stage
	stage, err := loadStage(root)
	if err != nil {
		return "", fmt.Errorf("Failed to load stage: %w", err)
	}

	if len(stage.Additions) == 0 && len(stage.Removals) == 0 {
		return "", fmt.Errorf("No changes added to the commit.")
	}

	// 3. Read current commit (parent)
	parentCommitId, err := headCommitID(root)
	if err != nil {
		return "", fmt.Errorf("Failed to read head commit id: %w", err)
	}
	parentCommit, err := loadCommit(root, parentCommitId)
	if err != nil {
		return "", fmt.Errorf("Failed to load head commit: %w", err)
	}

	// 4. Apply stage's changes to parent commit's Files
	// copy parent commit's files
	newFiles := make(map[string]string)
	for filename, ref := range parentCommit.Files {
		newFiles[filename] = ref
	}
	// for files in stage, apply changes to commited snapshot
	for fileToAdd, ref := range stage.Additions {
		newFiles[fileToAdd] = ref
	}
	for fileToRmv := range stage.Removals {
		delete(newFiles, fileToRmv)
	}

	// 5. Save commit
	newCommit := &Commit{
		Timestamp: time.Now(),
		Author:    "",
		Message:   message,
		Files:     newFiles,
		Parent:    parentCommitId,
	}
	newCommitId, err := saveCommit(root, newCommit)
	if err != nil {
		return "", fmt.Errorf("Failed to save commit: %w", err)
	}

	// 6. update the current branch to new commit
	branch, err := currentBranch(root) // .gitlet/HEAD
	if err != nil {
		return "", fmt.Errorf("Failed to update branch: %w", err)
	}
	branchPath := filepath.Join(root, ".gitlet", "refs", "heads", branch)
	if err := os.WriteFile(branchPath, []byte(newCommitId), 0644); err != nil {
		return "", fmt.Errorf("Failed to update current branch: %w", err)
	}

	// 7. clear the stage
	if err := saveStage(root, newStage()); err != nil {
		return "", fmt.Errorf("Failed to clear stage: %w", err)
	}
	return newCommitId, nil
}
