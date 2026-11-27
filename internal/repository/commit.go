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
