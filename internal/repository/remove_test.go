package repository

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func mustRemove(t *testing.T, root, name string) {
	t.Helper()
	if err := Remove(root, name); err != nil {
		t.Fatalf("Remove %s: %v", name, err)
	}
}

func assertWorkingFileMissing(t *testing.T, root, name string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, name)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("working file %s: error = %v, want file not found", name, err)
	}
}

func assertRemovalStage(t *testing.T, root, name string) {
	t.Helper()
	compareStages(t, &Stage{
		Additions: map[string]string{},
		Removals:  map[string]bool{name: true},
	}, mustLoadStage(t, root))
}

// Removing an untracked staged file only cancels its addition, preserving working edits.
func TestRemoveUntrackedStagedFile(t *testing.T) {
	root := setupTestRepository(t)
	writeTestFile(t, root, "a.txt", "A")
	mustAdd(t, root, "a.txt")
	blobID := assertStagedContent(t, root, "a.txt", "A")
	writeTestFile(t, root, "a.txt", "B")

	mustRemove(t, root, "a.txt")

	compareStages(t, newStage(), mustLoadStage(t, root))
	if data := readTestFile(t, root, "a.txt"); string(data) != "B" {
		t.Errorf("working content = %q, want B", data)
	}
	assertBlobContent(t, root, blobID, "A")
}

// A tracked file is deleted and staged for removal even without a staged addition.
func TestRemoveTrackedFile(t *testing.T) {
	root := setupTestRepository(t)
	commitTestFile(t, root, "a.txt", "A")
	writeTestFile(t, root, "a.txt", "working edits")

	mustRemove(t, root, "a.txt")

	assertRemovalStage(t, root, "a.txt")
	assertWorkingFileMissing(t, root, "a.txt")
}

// Removing a tracked staged file cancels its addition and preserves both content blobs.
func TestRemoveTrackedStagedFile(t *testing.T) {
	root := setupTestRepository(t)
	commitTestFile(t, root, "a.txt", "A")
	commit, err := headCommit(root)
	if err != nil {
		t.Fatalf("read head commit: %v", err)
	}
	writeTestFile(t, root, "a.txt", "B")
	mustAdd(t, root, "a.txt")
	stagedID := assertStagedContent(t, root, "a.txt", "B")

	mustRemove(t, root, "a.txt")

	assertRemovalStage(t, root, "a.txt")
	assertWorkingFileMissing(t, root, "a.txt")
	assertBlobContent(t, root, commit.Files["a.txt"], "A")
	assertBlobContent(t, root, stagedID, "B")
}

// Untracked, unstaged files have no reason for removal, whether present or missing.
func TestRemoveUntrackedFilePreservesStage(t *testing.T) {
	for _, name := range []string{"a.txt", "missing.txt"} {
		t.Run(name, func(t *testing.T) {
			root := setupTestRepository(t)
			writeTestFile(t, root, "a.txt", "A")
			writeTestFile(t, root, "b.txt", "B")
			mustAdd(t, root, "b.txt")
			stage := mustLoadStage(t, root)
			stage.Removals["c.txt"] = true
			mustSaveStage(t, root, stage)
			index := filepath.Join(".gitlet", "index")
			before := readTestFile(t, root, index)

			err := Remove(root, name)
			if err == nil || err.Error() != "No reason to remove the file." {
				t.Fatalf("error = %v, want No reason to remove the file.", err)
			}
			if !bytes.Equal(before, readTestFile(t, root, index)) {
				t.Error("failed Remove changed stage")
			}
			if data := readTestFile(t, root, "a.txt"); string(data) != "A" {
				t.Errorf("working content = %q, want A", data)
			}
			assertWorkingFileMissing(t, root, "missing.txt")
		})
	}
}

// A tracked file already missing from the working directory must still be staged for removal.
func TestRemoveMissingTrackedFile(t *testing.T) {
	root := setupTestRepository(t)
	commitTestFile(t, root, "a.txt", "A")

	mustRemove(t, root, "a.txt")

	assertRemovalStage(t, root, "a.txt")
	assertWorkingFileMissing(t, root, "a.txt")
}

// Repeating removal before committing keeps the same stage and does not fail on a missing file.
func TestRemoveAlreadyRemovedFile(t *testing.T) {
	root := setupTestRepository(t)
	commitTestFile(t, root, "a.txt", "A")
	writeTestFile(t, root, "a.txt", "A")
	mustRemove(t, root, "a.txt")
	index := filepath.Join(".gitlet", "index")
	before := readTestFile(t, root, index)

	mustRemove(t, root, "a.txt")

	if !bytes.Equal(before, readTestFile(t, root, index)) {
		t.Error("repeated Remove changed stage")
	}
	assertWorkingFileMissing(t, root, "a.txt")
}
