package repository

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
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
	commitRef, err := saveCommit(dirPath, commit)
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

	restoredCommit, err := loadCommit(dirPath, commitRef)
	if err != nil {
		t.Fatalf("Load commit: %v", err)
	}

	compareCommits(t, commit, restoredCommit)
}
