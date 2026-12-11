package repository

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Resolve full IDs and unique prefixes; reject missing, invalid, and ambiguous IDs.
func TestResolveCommitId(t *testing.T) {
	root := setupTestRepository(t)
	firstID := "ab1" + strings.Repeat("0", 37)
	secondID := "ab2" + strings.Repeat("0", 37)
	for _, id := range []string{firstID, secondID} {
		writeTestFile(t, root, filepath.Join(".gitlet", "commits", id), "fixture")
	}
	// Directories and non-ID files must not count as matching commits.
	directoryID := "ab1" + strings.Repeat("f", 37)
	if err := os.Mkdir(filepath.Join(root, ".gitlet", "commits", directoryID), 0755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, root, ".gitlet/commits/ab1-note", "not a commit")
	writeTestFile(t, root, filepath.Join(".gitlet", "commits", "ab1"+strings.Repeat("g", 37)), "invalid ID")

	for _, tc := range []struct {
		name, prefix, wantID, wantError string
	}{
		{"full ID", firstID, firstID, ""},
		{"unique odd-length prefix", "ab1", firstID, ""},

		{"missing full ID", strings.Repeat("f", 40), "", "No commit with that id exists."},
		{"missing prefix", "fff", "", "No commit with that id exists."},

		{"ambiguous prefix", "ab", "", "Ambiguous commit id."},
		{"empty prefix", "", "", "No commit with that id exists."},
		{"invalid prefix", "../HEAD", "", "No commit with that id exists."},
		{"prefix too long", strings.Repeat("a", 41), "", "No commit with that id exists."},
		{"non-hexadecimal prefix", "abg", "", "No commit with that id exists."},

		{"directory with full ID", directoryID, "", "No commit with that id exists."},
		{"directory-only prefix", directoryID[:4], "", "No commit with that id exists."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id, err := resolveCommitId(root, tc.prefix)
			if id != tc.wantID {
				t.Errorf("ID = %q, want %q", id, tc.wantID)
			}
			if tc.wantError == "" {
				if err != nil {
					t.Fatalf("resolveCommitId: %v", err)
				}
			} else if err == nil || err.Error() != tc.wantError {
				t.Errorf("error = %v, want %q", err, tc.wantError)
			}
		})
	}
}

// A unique short ID must restore the same file as its full commit ID.
func TestCheckoutFileFromShortCommitId(t *testing.T) {
	root := setupTestRepository(t)
	stageTestFile(t, root, "a.txt", "saved version\n")
	id, commit := mustCreateCommit(t, root, "saved")
	// Choose a deterministic unique prefix, even if the first few digits collide.
	length := 1
	for strings.HasPrefix(commit.Parent, id[:length]) {
		length++
	}
	writeTestFile(t, root, "a.txt", "working edit\n")
	if err := CheckoutFile(root, id[:length], "a.txt"); err != nil {
		t.Fatalf("CheckoutFile: %v", err)
	}
	assertTestFileContent(t, root, "a.txt", "saved version\n")
}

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
