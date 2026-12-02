package repository

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Helpers check setup errors and use t.Helper to report failures at the call site.
func writeTestFile(t *testing.T, root, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func readTestFile(t *testing.T, root, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return data
}

func mustAdd(t *testing.T, root, name string) {
	t.Helper()
	if err := Add(root, name); err != nil {
		t.Fatalf("Add %s: %v", name, err)
	}
}

func mustLoadStage(t *testing.T, root string) *Stage {
	t.Helper()
	stage, err := loadStage(root)
	if err != nil {
		t.Fatalf("load stage: %v", err)
	}
	return stage
}

func mustSaveStage(t *testing.T, root string, stage *Stage) {
	t.Helper()
	if err := saveStage(root, stage); err != nil {
		t.Fatalf("save stage: %v", err)
	}
}

func assertBlobContent(t *testing.T, root, id, want string) {
	t.Helper()
	data, err := loadBlob(root, id)
	if err != nil {
		t.Fatalf("load blob %q: %v", id, err)
	}
	if string(data) != want {
		t.Errorf("blob content = %q, want %q", data, want)
	}
}

func assertStagedContent(t *testing.T, root, name, want string) string {
	t.Helper()
	id, exists := mustLoadStage(t, root).Additions[name]
	if !exists || id == "" {
		t.Fatalf("missing valid staging entry for %s", name)
	}
	assertBlobContent(t, root, id, want)
	return id
}

func assertNotStaged(t *testing.T, root, name string) {
	t.Helper()
	if id, exists := mustLoadStage(t, root).Additions[name]; exists {
		t.Errorf("unexpected staging entry %s=%q", name, id)
	}
}

// commitTestFile creates a fixture commit and advances the current branch.
// It does not depend on the commit command or overwrite the parent commit.
func commitTestFile(t *testing.T, root, name, content string) {
	t.Helper()
	parent, err := headCommitID(root)
	if err != nil {
		t.Fatalf("read parent ID: %v", err)
	}
	commit, err := headCommit(root)
	if err != nil {
		t.Fatalf("read parent commit: %v", err)
	}
	id, err := saveBlob(root, []byte(content))
	if err != nil {
		t.Fatalf("save fixture blob: %v", err)
	}
	commit.Files[name] = id
	commit.Parent = parent
	commit.Message = "test fixture"
	commit.Timestamp = time.Unix(1, 0).UTC()
	commitID, err := saveCommit(root, commit)
	if err != nil {
		t.Fatalf("save fixture commit: %v", err)
	}
	branch, err := currentBranch(root)
	if err != nil {
		t.Fatalf("read current branch: %v", err)
	}
	writeTestFile(t, root, filepath.Join(".gitlet", "refs", "heads", branch), commitID)
}

// Adding an untracked file stores its content and records its blob ID in the stage.
func TestAddNewFile(t *testing.T) {
	root := setupTestRepository(t)
	writeTestFile(t, root, "a.txt", "A")
	mustAdd(t, root, "a.txt") 
	assertStagedContent(t, root, "a.txt", "A")
}

// Editing the working file after Add must leave the staged ID and content unchanged.
func TestAddPreservesSnapshot(t *testing.T) {
	root := setupTestRepository(t)
	writeTestFile(t, root, "a.txt", "A")
	mustAdd(t, root, "a.txt")
	originalID := assertStagedContent(t, root, "a.txt", "A")
	writeTestFile(t, root, "a.txt", "B")
	if id := assertStagedContent(t, root, "a.txt", "A"); id != originalID {
		t.Errorf("staged ID changed: %s -> %s", originalID, id)
	}
	if data := readTestFile(t, root, "a.txt"); string(data) != "B" {
		t.Errorf("working content = %q, want B", data)
	}
}

// Adding a modified file again replaces its staged ID while preserving the old blob.
func TestAddUpdatesStagedFile(t *testing.T) {
	root := setupTestRepository(t)
	writeTestFile(t, root, "a.txt", "A")
	mustAdd(t, root, "a.txt")
	originalID := assertStagedContent(t, root, "a.txt", "A")
	writeTestFile(t, root, "a.txt", "B")
	mustAdd(t, root, "a.txt")
	if id := assertStagedContent(t, root, "a.txt", "B"); id == originalID {
		t.Error("staged ID did not change")
	}
	assertBlobContent(t, root, originalID, "A")
}

// A file matching the current commit must not create a staged addition.
func TestAddUnchangedTrackedFile(t *testing.T) {
	root := setupTestRepository(t)
	commitTestFile(t, root, "a.txt", "A")
	writeTestFile(t, root, "a.txt", "A")
	mustAdd(t, root, "a.txt")
	assertNotStaged(t, root, "a.txt")
}

// Restoring committed content and adding again removes the previously staged change.
func TestAddRestoredFileUnstagesAddition(t *testing.T) {
	root := setupTestRepository(t)
	commitTestFile(t, root, "a.txt", "A")
	writeTestFile(t, root, "a.txt", "B")
	mustAdd(t, root, "a.txt")
	assertStagedContent(t, root, "a.txt", "B")
	writeTestFile(t, root, "a.txt", "A")
	mustAdd(t, root, "a.txt")
	assertNotStaged(t, root, "a.txt")
}

// Adding a file cancels its staged removal, whether its content is unchanged or modified.
func TestAddCancelsRemoval(t *testing.T) {
	for _, content := range []string{"A", "B"} {
		t.Run(content, func(t *testing.T) {
			root := setupTestRepository(t)
			commitTestFile(t, root, "a.txt", "A")
			stage := mustLoadStage(t, root)
			stage.Removals["a.txt"] = true
			mustSaveStage(t, root, stage)
			writeTestFile(t, root, "a.txt", content)
			mustAdd(t, root, "a.txt")
			if _, exists := mustLoadStage(t, root).Removals["a.txt"]; exists {
				t.Error("removal entry still exists")
			}
			// A matches the commit; B must be staged as a new version.
			if content == "A" {
				assertNotStaged(t, root, "a.txt")
			} else {
				assertStagedContent(t, root, "a.txt", content)
			}
		})
	}
}

// Adding a missing file returns the expected error and leaves the index bytes unchanged.
func TestAddMissingFilePreservesStage(t *testing.T) {
	root := setupTestRepository(t)
	writeTestFile(t, root, "b.txt", "B")
	mustAdd(t, root, "b.txt")
	index := filepath.Join(".gitlet", "index")
	before := readTestFile(t, root, index)
	err := Add(root, "missing.txt")
	if err == nil || err.Error() != "File does not exist." {
		t.Fatalf("error = %v, want File does not exist.", err)
	}
	if !bytes.Equal(before, readTestFile(t, root, index)) {
		t.Error("failed Add changed stage")
	}
}

// Add rejects a working directory that has not been initialized.
func TestAddOutsideRepository(t *testing.T) {
	err := Add(t.TempDir(), "a.txt")
	if err == nil || err.Error() != "Not in an initialized Gitlet directory." {
		t.Fatalf("unexpected error: %v", err)
	}
}

// Adding one file preserves other staged additions and removals.
func TestAddPreservesOtherEntries(t *testing.T) {
	root := setupTestRepository(t)
	writeTestFile(t, root, "b.txt", "B")
	mustAdd(t, root, "b.txt")
	originalID := assertStagedContent(t, root, "b.txt", "B")
	stage := mustLoadStage(t, root)
	stage.Removals["c.txt"] = true
	mustSaveStage(t, root, stage)
	writeTestFile(t, root, "a.txt", "A")
	mustAdd(t, root, "a.txt")
	assertStagedContent(t, root, "a.txt", "A")
	stage = mustLoadStage(t, root)
	if stage.Additions["b.txt"] != originalID {
		t.Error("b.txt staging entry changed")
	}
	if !stage.Removals["c.txt"] {
		t.Error("c.txt removal entry lost")
	}
	if len(stage.Additions) != 2 || len(stage.Removals) != 1 {
		t.Errorf("unexpected stage entries: %+v", stage)
	}
}
