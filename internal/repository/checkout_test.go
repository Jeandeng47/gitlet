package repository

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Restore HEAD contents whether the working file was edited or deleted.
func TestCheckoutFileFromHEAD(t *testing.T) {
	for _, tc := range []struct {
		name    string
		deleted bool
	}{
		{"modified file", false},
		{"deleted file", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := setupTestRepository(t)
			stageTestFile(t, root, "a.txt", "committed\n")
			mustCreateCommit(t, root, "save a")

			// Step 1: Change or delete the working file after committing.
			if tc.deleted {
				if err := os.Remove(filepath.Join(root, "a.txt")); err != nil {
					t.Fatal(err)
				}
			} else {
				writeTestFile(t, root, "a.txt", "working edit\n")
			}
			before := commitRepoSnapshot(t, root)

			// Step 2: An empty ID selects HEAD and restores the saved contents.
			if err := CheckoutFile(root, "", "a.txt"); err != nil {
				t.Fatalf("CheckoutFile: %v", err)
			}
			assertTestFileContent(t, root, "a.txt", "committed\n")
			if !reflect.DeepEqual(before, commitRepoSnapshot(t, root)) {
				t.Error("checkout changed repository files")
			}
		})
	}
}

// Restore an older version without changing the stage, HEAD, or other files.
func TestCheckoutFileFromOlderCommit(t *testing.T) {
	root := setupTestRepository(t)
	stageTestFile(t, root, "a.txt", "first version\n")
	firstID, _ := mustCreateCommit(t, root, "first")
	stageTestFile(t, root, "a.txt", "second version\n")
	mustCreateCommit(t, root, "second")

	// Leave both a staged version and a later working edit.
	stageTestFile(t, root, "a.txt", "staged version\n")
	writeTestFile(t, root, "a.txt", "working edit\n")
	writeTestFile(t, root, "other.txt", "do not change\n")
	stageTestRemoval(t, root, "removed.txt")
	before := commitRepoSnapshot(t, root)

	if err := CheckoutFile(root, firstID, "a.txt"); err != nil {
		t.Fatalf("CheckoutFile: %v", err)
	}
	assertTestFileContent(t, root, "a.txt", "first version\n")
	assertTestFileContent(t, root, "other.txt", "do not change\n")
	assertStagedContent(t, root, "a.txt", "staged version\n")
	if !reflect.DeepEqual(before, commitRepoSnapshot(t, root)) {
		t.Error("checkout changed the stage, branch references, or saved objects")
	}
}

// Common failures must leave the working file and repository unchanged.
func TestCheckoutFileRejectsMissingData(t *testing.T) {
	for _, tc := range []struct {
		name      string
		want      string
		missingID bool
	}{
		{"missing commit", "No commit with that id exists.", true},
		{"file absent from commit", "File does not exist in that commit.", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := setupTestRepository(t)
			id, err := headCommitID(root)
			if err != nil {
				t.Fatal(err)
			}
			if tc.missingID {
				id = strings.Repeat("0", 40)
			}
			stageTestFile(t, root, "a.txt", "staged\n")
			writeTestFile(t, root, "a.txt", "keep working file\n")
			before := commitRepoSnapshot(t, root)

			err = CheckoutFile(root, id, "a.txt")
			if err == nil || err.Error() != tc.want {
				t.Errorf("error = %v, want %q", err, tc.want)
			}
			assertTestFileContent(t, root, "a.txt", "keep working file\n")
			if !reflect.DeepEqual(before, commitRepoSnapshot(t, root)) {
				t.Error("rejected checkout changed repository files")
			}
		})
	}
}

// A missing blob must be detected before the working file is overwritten.
func TestCheckoutFileMissingBlob(t *testing.T) {
	root := setupTestRepository(t)
	stageTestFile(t, root, "a.txt", "saved\n")
	id, commit := mustCreateCommit(t, root, "save a")
	writeTestFile(t, root, "a.txt", "keep working file\n")
	if err := os.Remove(filepath.Join(root, ".gitlet", "blobs", commit.Files["a.txt"])); err != nil {
		t.Fatal(err)
	}
	before := commitRepoSnapshot(t, root)

	err := CheckoutFile(root, id, "a.txt")
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("error = %v, want a wrapped missing-blob error", err)
	}
	assertTestFileContent(t, root, "a.txt", "keep working file\n")
	if !reflect.DeepEqual(before, commitRepoSnapshot(t, root)) {
		t.Error("failed checkout changed repository files")
	}
}
