package repository

import (
	"fmt"
	"testing"
	"time"
)

// Use a fixed local timezone so expected dates do not depend on the computer.
// These tests must not run in parallel because time.Local is shared.
func useLogTimezone(t *testing.T, location *time.Location) {
	t.Helper()
	previous := time.Local
	time.Local = location
	t.Cleanup(func() {
		time.Local = previous
	})
}

func mustLog(t *testing.T, root string) string {
	t.Helper()
	output, err := Log(root)
	if err != nil {
		t.Fatalf("Log: %v", err)
	}
	return output
}

// Build expected entries for commits whose timestamps are created by the tests.
func expectedLogEntry(id string, commit *Commit) string {
	date := commit.Timestamp.Local().Format("Mon Jan 2 15:04:05 2006 -0700")
	return fmt.Sprintf("===\ncommit %s\nAuthor: %s\nDate: %s\n%s\n\n", id, commit.Author, date, commit.Message)
}

// Init must produce one entry with a full ID, the epoch date, and a final blank line.
func TestLogInitialCommit(t *testing.T) {
	useLogTimezone(t, time.UTC)
	root := setupTestRepository(t)
	id, err := headCommitID(root)
	if err != nil {
		t.Fatal(err)
	}

	want := "===\ncommit " + id + "\nAuthor: \nDate: Thu Jan 1 00:00:00 1970 +0000\ninitial commit\n\n"
	if got := mustLog(t, root); got != want {
		t.Errorf("Log = %q, want %q", got, want)
	}
}

// Follow the parent chain from the newest commit through the initial commit.
func TestLogConsecutiveHistory(t *testing.T) {
	useLogTimezone(t, time.UTC)
	root := setupTestRepository(t)
	initialID, err := headCommitID(root)
	if err != nil {
		t.Fatal(err)
	}
	initial, err := loadCommit(root, initialID)
	if err != nil {
		t.Fatal(err)
	}

	// Step 1: Create two commits using the existing test helpers.
	stageTestFile(t, root, "a.txt", "A")
	firstID, first := mustCreateCommit(t, root, "first commit with spaces")
	stageTestFile(t, root, "b.txt", "B")
	secondID, second := mustCreateCommit(t, root, "second commit")

	// Step 2: Compare the entire output, including entry order and blank lines.
	want := expectedLogEntry(secondID, second) + expectedLogEntry(firstID, first) + expectedLogEntry(initialID, initial)
	if got := mustLog(t, root); got != want {
		t.Errorf("Log = %q, want %q", got, want)
	}
}
