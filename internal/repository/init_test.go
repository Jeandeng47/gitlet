package repository

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestInit(t *testing.T) {
	root := t.TempDir()

	if err := Init(root); err != nil {
		t.Fatalf("Init: %v", err)
	}
	gitDir := filepath.Join(root, ".gitlet")

	// check HEAD file: "master"
	head, err := os.ReadFile(filepath.Join(gitDir, "HEAD"))
	if err != nil {
		t.Fatalf("read HEAD: %v", err)
	}
	if string(head) != "master" {
		t.Fatalf("HEAD = %q, want master", head)
	}

	// Check refs/heads/master.
	refPath := filepath.Join(gitDir, "refs", "heads", string(head))
	ref, err := os.ReadFile(refPath)
	if err != nil {
		t.Fatalf("read branch reference: %v", err)
	}

	// check commits
	commit, err := loadCommit(filepath.Join(gitDir, "commits"), string(ref))
	if err != nil {
		t.Fatalf("load initial commit: %v", err)
	}

	expectedCommit := &Commit{
		Timestamp: time.Unix(0, 0).UTC(),
		Author:    "",
		Message:   "initial commit",
		Files:     make(map[string]string),
		Parent:    "",
	}
	compareCommits(t, expectedCommit, commit)
}

func TestInitRejectsExistingRepository(t *testing.T) {
	root := t.TempDir()
	if err := Init(root); err != nil {
		t.Fatal(err)
	}
	gitDir := filepath.Join(root, ".gitlet")
	refPath := filepath.Join(gitDir, "refs", "heads", "master")
	ref, err := os.ReadFile(refPath)
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{filepath.Join(gitDir, "HEAD"), refPath, filepath.Join(gitDir, "commits", string(ref))}
	before := make(map[string][]byte)
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		before[path] = data
	}
	err = Init(root)
	const want = "A Gitlet version-control system already exists in the current directory."
	if err == nil || err.Error() != want {
		t.Fatalf("second Init error = %v, want %q", err, want)
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, before[path]) {
			t.Errorf("reinitialization changed %s", path)
		}
	}
}

func TestInitialCommitIDIsStable(t *testing.T) {
	var firstID string
	for i := 0; i < 2; i++ {
		root := t.TempDir()
		if err := Init(root); err != nil {
			t.Fatal(err)
		}
		ref, err := os.ReadFile(filepath.Join(root, ".gitlet", "refs", "heads", "master"))
		if err != nil {
			t.Fatal(err)
		}
		if len(ref) != 40 {
			t.Fatalf("initial commit ID = %q, want 40 hexadecimal characters", ref)
		}
		if i == 0 {
			firstID = string(ref)
		} else if string(ref) != firstID {
			t.Errorf("initial commit IDs differ: %s and %s", firstID, ref)
		}
	}
}
