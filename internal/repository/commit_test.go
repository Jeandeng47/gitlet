package repository

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func compareTime(t *testing.T, fieldName string, expected, actual time.Time) {
	t.Helper()
	if !expected.Equal(actual) {
		t.Errorf("Field %s mismatch: expected %v, got %v", fieldName, expected, actual)
	}
}

func compareField(t *testing.T, fieldName string, expected, actual any) {
	t.Helper()
	if expected != actual {
		t.Errorf("Field %s mismatch: expected %v, got %v", fieldName, expected, actual)
	}
}

func compareMaps(t *testing.T, fieldName string, expected, actual map[string]string) {
	t.Helper()
	if len(expected) != len(actual) {
		t.Errorf("Field %s mismatch: expected map length %d, got %d", fieldName, len(expected), len(actual))
		return
	}
	for key, expectedValue := range expected {
		actualValue, exists := actual[key]
		if !exists {
			t.Errorf("Field %s mismatch: key %s missing in actual map", fieldName, key)
			continue
		}
		if expectedValue != actualValue {
			t.Errorf("Field %s mismatch: for key %s, expected value %v, got %v", fieldName, key, expectedValue, actualValue)
		}
	}
}

func compareCommits(t *testing.T, expected, actual *Commit) {
	t.Helper()
	compareTime(t, "Timestamp", expected.Timestamp, actual.Timestamp)
	compareField(t, "Author", expected.Author, actual.Author)
	compareField(t, "Message", expected.Message, actual.Message)
	compareMaps(t, "Files", expected.Files, actual.Files)
	compareField(t, "Parent", expected.Parent, actual.Parent)
}

func TestInitCommit(t *testing.T) {
	initCommit := &Commit{
		Timestamp: time.Unix(0, 0),
		Author:    "test_user",
		Message:   "initial commit",
		Files:     make(map[string]string),
		Parent:    "",
	}

	data, err := json.Marshal(initCommit)
	if err != nil {
		t.Fatalf("Failed to marshal commit: %v", err)
	}

	var decodedCommit Commit
	err = json.Unmarshal(data, &decodedCommit)
	if err != nil {
		t.Fatalf("Failed to unmarshal commit: %v", err)
	}

	compareCommits(t, initCommit, &decodedCommit)
}

func TestSaveAndLoadCommit(t *testing.T) {
	tmpDir := t.TempDir()
	dirPath := filepath.Join(tmpDir, ".gitlet", "commits")
	err := os.MkdirAll(dirPath, 0755)
	if err != nil {
		t.Fatalf("Create directory: %v", err)
	}

	commit := &Commit{
		Timestamp: time.Unix(0, 0).UTC(),
		Author:    "test_user",
		Message:   "save and load",
		Files: map[string]string{
			"a.txt": "test-blob-id-a",
			"b.txt": "test-blob-id-b",
		},
		Parent: "",
	}
	commitRef, err := saveCommit(tmpDir, commit)
	if err != nil {
		t.Fatalf("Save commit: %v", err)
	}

	// read data written to ./.gitlet/commits/file
	filePath := filepath.Join(dirPath, commitRef)
	data, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("Read commit: %v", err)
	}

	// compare commit id and id hashed from data
	hashed := sha1.Sum(data)
	if hexed := hex.EncodeToString(hashed[:]); hexed != commitRef {
		t.Errorf("commit id = %q, content hash = %q", commitRef, hexed)
	}

	restoredCommit, err := loadCommit(tmpDir, commitRef)
	if err != nil {
		t.Fatalf("Load commit: %v", err)
	}

	compareCommits(t, commit, restoredCommit)
}

// Write and stage one file using the public Add command.
func stageTestFile(t *testing.T, root, name, content string) {
	t.Helper()
	writeTestFile(t, root, name, content)
	mustAdd(t, root, name)
}

// Prepare a removal without depending on an rm command.
func stageTestRemoval(t *testing.T, root, name string) {
	t.Helper()
	stage := mustLoadStage(t, root)
	stage.Removals[name] = true
	mustSaveStage(t, root, stage)
}

func assertEmptyCommitStage(t *testing.T, root string) {
	t.Helper()
	compareStages(t, newStage(), mustLoadStage(t, root))
}

func assertCommitRejected(t *testing.T, root, message, want string) {
	t.Helper()
	id, err := CreateCommit(root, message)
	if err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}
	if id != "" {
		t.Errorf("ID = %q on rejected commit", id)
	}
}

func assertTestFileContent(t *testing.T, root, name, want string) {
	t.Helper()
	compareField(t, name, want, string(readTestFile(t, root, name)))
}

// Create a commit and reload its persisted snapshot.
func mustCreateCommit(t *testing.T, root, message string) (string, *Commit) {
	t.Helper()
	id, err := CreateCommit(root, message)
	if err != nil {
		t.Fatalf("CreateCommit: %v", err)
	}
	c, err := loadCommit(root, id)
	if err != nil {
		t.Fatalf("load returned commit: %v", err)
	}
	return id, c
}

// Apply staged changes while preserving the parent and working files.
func TestCreateCommitSnapshot(t *testing.T) {
	root := setupTestRepository(t)
	commitTestFile(t, root, "keep.txt", "keep")
	commitTestFile(t, root, "edit.txt", "old")
	commitTestFile(t, root, "remove.txt", "remove")

	// Save the parent snapshot before staging changes.
	parentID, err := headCommitID(root)
	if err != nil {
		t.Fatal(err)
	}
	parentPath := filepath.Join(".gitlet", "commits", parentID)
	parentBytes := readTestFile(t, root, parentPath)
	parent, err := loadCommit(root, parentID)
	if err != nil {
		t.Fatal(err)
	}

	for name, content := range map[string]string{"edit.txt": "staged edit", "new.txt": "new"} {
		stageTestFile(t, root, name, content)
	}
	stageTestRemoval(t, root, "remove.txt")
	stage := mustLoadStage(t, root)
	want := map[string]string{"keep.txt": parent.Files["keep.txt"], "edit.txt": stage.Additions["edit.txt"], "new.txt": stage.Additions["new.txt"]}
	
	// Changes after Add must not enter the commit.
	writeTestFile(t, root, "edit.txt", "unstaged edit")
	if err := os.Remove(filepath.Join(root, "new.txt")); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, root, "untracked.txt", "untracked")
	// Verify the saved snapshot and unchanged files.
	id, c := mustCreateCommit(t, root, "snapshot")
	compareMaps(t, "Files", want, c.Files)
	compareField(t, "Parent", parentID, c.Parent)
	compareField(t, "Message", "snapshot", c.Message)
	data := readTestFile(t, root, filepath.Join(".gitlet", "commits", id))
	if wantID := fmt.Sprintf("%x", sha1.Sum(data)); id != wantID {
		t.Errorf("ID = %q, content hash = %q", id, wantID)
	}
	assertTestFileContent(t, root, parentPath, string(parentBytes))
	assertBlobContent(t, root, c.Files["edit.txt"], "staged edit")
	assertTestFileContent(t, root, "edit.txt", "unstaged edit")
	if _, err := os.Stat(filepath.Join(root, "new.txt")); !os.IsNotExist(err) {
		t.Errorf("deleted working file was restored: %v", err)
	}
}

// Record the current time for a new commit.
func TestCreateCommitTimestamp(t *testing.T) {
	root := setupTestRepository(t)
	stageTestFile(t, root, "a", "A")
	before := time.Now().Add(-time.Second)
	_, c := mustCreateCommit(t, root, "timestamp")
	after := time.Now().Add(time.Second)
	if c.Timestamp.Before(before) || c.Timestamp.After(after) {
		t.Errorf("timestamp = %v, want current time between %v and %v", c.Timestamp, before, after)
	}
}

// Advance only the active branch and clear additions and removals.
func TestCreateCommitUpdatesCurrentBranchAndClearsStage(t *testing.T) {
	root := setupTestRepository(t)
	commitTestFile(t, root, "remove", "old")
	master := readTestFile(t, root, ".gitlet/refs/heads/master")
	writeTestFile(t, root, ".gitlet/refs/heads/feature", string(master))
	writeTestFile(t, root, ".gitlet/HEAD", "feature")
	stageTestFile(t, root, "a", "A")
	stageTestRemoval(t, root, "remove")
	id, _ := mustCreateCommit(t, root, "feature commit")
	assertTestFileContent(t, root, ".gitlet/refs/heads/feature", id)
	assertTestFileContent(t, root, ".gitlet/refs/heads/master", string(master))
	assertTestFileContent(t, root, ".gitlet/HEAD", "feature")
	assertEmptyCommitStage(t, root)
}

// Allow a commit containing only staged removals.
func TestCreateCommitRemovalOnly(t *testing.T) {
	root := setupTestRepository(t)
	commitTestFile(t, root, "a", "A")
	stageTestRemoval(t, root, "a")
	_, c := mustCreateCommit(t, root, "remove a")
	if len(c.Files) != 0 {
		t.Errorf("Files = %v, want empty", c.Files)
	}
	assertEmptyCommitStage(t, root)
}

// Link consecutive commits and retain previously tracked files.
func TestCreateCommitConsecutiveHistory(t *testing.T) {
	root := setupTestRepository(t)
	stageTestFile(t, root, "a", "A")
	first, _ := mustCreateCommit(t, root, "first")
	stageTestFile(t, root, "b", "B")
	second, c := mustCreateCommit(t, root, "second")
	if first == second {
		t.Error("distinct commits have same ID")
	}
	compareField(t, "Parent", first, c.Parent)
	if len(c.Files) != 2 {
		t.Errorf("Files = %v, want a and b", c.Files)
	}
	assertBlobContent(t, root, c.Files["a"], "A")
	assertBlobContent(t, root, c.Files["b"], "B")
}

// Capture all repository files so rejected commands cannot silently mutate state.
func commitRepoSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	snapshot := make(map[string]string)
	err := filepath.WalkDir(filepath.Join(root, ".gitlet"), func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			snapshot[path] = string(data)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

// Reject invalid input without changing any repository files.
func TestCreateCommitRejectsInvalidInput(t *testing.T) {
	for _, tc := range []struct {
		name, message, want string
		staged              bool
	}{
		{"empty message", "", "Please enter a commit message.", true},
		{"empty stage", "message", "No changes added to the commit.", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := setupTestRepository(t)
			if tc.staged {
				stageTestFile(t, root, "a", "A")
			}
			before := commitRepoSnapshot(t, root)
			assertCommitRejected(t, root, tc.message, tc.want)
			if !reflect.DeepEqual(before, commitRepoSnapshot(t, root)) {
				t.Error("rejected commit changed repository")
			}
		})
	}
}

// Reject a missing repository or a regular file named .gitlet.
func TestCreateCommitOutsideRepository(t *testing.T) {
	for _, regularFile := range []bool{false, true} {
		t.Run(fmt.Sprintf("gitletIsFile=%v", regularFile), func(t *testing.T) {
			root := t.TempDir()
			if regularFile {
				writeTestFile(t, root, ".gitlet", "file")
			}
			assertCommitRejected(t, root, "message", "Not in an initialized Gitlet directory.")
		})
	}
}
