package repository

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Resolve a full commit ID or a unique hexadecimal prefix.
func resolveCommitId(root, prefix string) (string, error) {
	if prefix == "" || len(prefix) > 40 || strings.Trim(prefix, "0123456789abcdef") != "" {
		return "", fmt.Errorf("No commit with that id exists.")
	}
	commitsDir := filepath.Join(root, ".gitlet", "commits")

	// case full ID: check directly.
	if len(prefix) == 40 {
		info, err := os.Stat(filepath.Join(commitsDir, prefix))
		if err == nil && info.Mode().IsRegular() {
			return prefix, nil
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("Failed to read commit %s: %w", prefix, err)
		}
		return "", fmt.Errorf("No commit with that id exists.")
	}

	// case short prefix: must match exactly one saved commit.
	entries, err := os.ReadDir(commitsDir)
	if err != nil {
		return "", fmt.Errorf("Failed to read commits directory: %w", err)
	}
	var matchedID string
	for _, entry := range entries {
		id := entry.Name()
		if !entry.Type().IsRegular() || len(id) != 40 || !strings.HasPrefix(id, prefix) ||
			strings.Trim(id, "0123456789abcdef") != "" {
			continue
		}
		// prefix matches more than one id
		if matchedID != "" {
			return "", fmt.Errorf("Ambiguous commit id.")
		}
		matchedID = id
	}
	if matchedID == "" {
		return "", fmt.Errorf("No commit with that id exists.")
	}
	return matchedID, nil
}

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

	resolvedID, err := resolveCommitId(root, commitID)
	if err != nil {
		return err
	}

	commit, err := loadCommit(root, resolvedID)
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
