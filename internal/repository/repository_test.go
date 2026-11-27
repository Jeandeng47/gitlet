package repository

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func setupTestRepository(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := Init(root); err != nil {
		t.Fatalf("Init: %v", err)
	}
	return root
}

func TestCurrentBranch(t *testing.T) {
	root := setupTestRepository(t)

	currBranch, err := currentBranch(root)
	if err != nil {
		t.Fatalf("Get current branch: %v", err)
	}
	if currBranch != "master" {
		t.Errorf("Expect branch master, actual branch: %s", currBranch)
	}
}

func TestHeadCommitID(t *testing.T) {
	root := setupTestRepository(t)

	headCommitID, err := headCommitID(root)
	if err != nil {
		t.Fatalf("Get head commit id: %v", err)
	}
	if len(headCommitID) != 40 {
		t.Errorf("Expect length 40, actual length: %d", len(headCommitID))
	}

	filePath := filepath.Join(root, ".gitlet", "refs", "heads", "master")
	headId, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("Read head commit: %v", err)
	}
	if headCommitID != string(headId) {
		t.Errorf("Returned commit %s, actual commit: %s", headCommitID, string(headId))
	}

}

func TestHeadCommit(t *testing.T) {
	root := setupTestRepository(t)
	commit, err := headCommit(root)
	if err != nil {
		t.Fatalf("headCommit: %v", err)
	}
	if commit == nil {
		t.Fatal("headCommit returned nil commit")
	}
	if commit.Message != "initial commit" {
		t.Errorf("Message = %q, want initial commit", commit.Message)
	}
	if commit.Parent != "" {
		t.Errorf("Parent = %q, want empty", commit.Parent)
	}
	if len(commit.Files) != 0 {
		t.Errorf("Files = %v, want empty", commit.Files)
	}
	if !commit.Timestamp.Equal(time.Unix(0, 0).UTC()) {
		t.Errorf("Timestamp = %v, want Unix epoch", commit.Timestamp)
	}
}

func TestHeadCommitMissingFile(t *testing.T) {
	root := setupTestRepository(t)
	id, err := headCommitID(root)
	if err != nil {
		t.Fatalf("headCommitID: %v", err)
	}
	if err := os.Remove(filepath.Join(root, ".gitlet", "commits", id)); err != nil {
		t.Fatalf("remove commit: %v", err)
	}
	commit, err := headCommit(root)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("headCommit error = %v, want file not found", err)
	}
	if commit != nil {
		t.Errorf("commit = %v, want nil", commit)
	}
}

func TestHeadCommitInvalidJSON(t *testing.T) {
	root := setupTestRepository(t)
	id, err := headCommitID(root)
	if err != nil {
		t.Fatalf("headCommitID: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, ".gitlet", "commits", id), []byte("invalid json"), 0644); err != nil {
		t.Fatalf("write invalid commit: %v", err)
	}
	commit, err := headCommit(root)
	var syntaxErr *json.SyntaxError
	if !errors.As(err, &syntaxErr) {
		t.Fatalf("headCommit error = %v, want JSON syntax error", err)
	}
	if commit != nil {
		t.Errorf("commit = %v, want nil", commit)
	}
}
