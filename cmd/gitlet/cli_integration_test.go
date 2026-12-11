package main_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"gitlet/internal/repository"
)

// cliTest runs the real program in an isolated working directory.
// Repository types are used only to read saved data, not to run commands.
type cliTest struct {
	binary string
	root   string
}

// Build once so all scenarios test the same CLI binary.
func buildCLI(t *testing.T) string {
	t.Helper()
	name := "gitlet"
	if os.PathSeparator == '\\' {
		name += ".exe"
	}
	binary := filepath.Join(t.TempDir(), name)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	// Go tests start in this package directory. GOFLAGS is inherited.
	cmd := exec.CommandContext(ctx, "go", "build", "-o", binary, ".")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	return binary
}

// Each call starts a new process and checks the exact command output.
func (cli cliTest) run(t *testing.T, want string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, cli.binary, args...)
	cmd.Dir = cli.root
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("gitlet %q: %v\nstdout: %s\nstderr: %s", args, err, stdout.String(), stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("gitlet %q: unexpected stderr %q", args, stderr.String())
	}
	if got := stdout.String(); got != want {
		t.Fatalf("gitlet %q: stdout = %q, want %q", args, got, want)
	}
}

func (cli cliTest) write(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(cli.root, name), []byte(content), 0644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func (cli cliTest) read(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(cli.root, name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(data)
}

func (cli cliTest) readJSON(t *testing.T, name string, target any) {
	t.Helper()
	if err := json.Unmarshal([]byte(cli.read(t, name)), target); err != nil {
		t.Fatalf("decode %s: %v", name, err)
	}
}

func (cli cliTest) stage(t *testing.T) repository.Stage {
	t.Helper()
	var stage repository.Stage
	cli.readJSON(t, ".gitlet/index", &stage)
	return stage
}

func (cli cliTest) headID(t *testing.T) string {
	t.Helper()
	branch := cli.read(t, ".gitlet/HEAD")
	id := cli.read(t, filepath.Join(".gitlet", "refs", "heads", branch))
	if _, err := hex.DecodeString(id); err != nil || len(id) != 40 {
		t.Fatalf("commit ID = %q, want 40 hexadecimal characters", id)
	}
	return id
}

func (cli cliTest) commit(t *testing.T, id string) repository.Commit {
	t.Helper()
	var commit repository.Commit
	cli.readJSON(t, filepath.Join(".gitlet", "commits", id), &commit)
	return commit
}

func (cli cliTest) assertBlob(t *testing.T, commit repository.Commit, name, want string) {
	t.Helper()
	id, exists := commit.Files[name]
	if !exists {
		t.Fatalf("commit does not track %s", name)
	}
	if got := cli.read(t, filepath.Join(".gitlet", "blobs", id)); got != want {
		t.Errorf("saved %s = %q, want %q", name, got, want)
	}
}

func (cli cliTest) assertEmptyStage(t *testing.T) {
	t.Helper()
	stage := cli.stage(t)
	if len(stage.Additions) != 0 || len(stage.Removals) != 0 {
		t.Errorf("stage = %+v, want no additions or removals", stage)
	}
}

// Save all file contents to detect changes after a rejected command.
func (cli cliTest) snapshot(t *testing.T) map[string]string {
	t.Helper()
	files := make(map[string]string)
	err := filepath.WalkDir(cli.root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		name, err := filepath.Rel(cli.root, path)
		if err != nil {
			return err
		}
		files[name] = cli.read(t, name)
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot working directory: %v", err)
	}
	return files
}

func TestCLIIntegration(t *testing.T) {
	binary := buildCLI(t)
	newCLI := func(t *testing.T) cliTest {
		t.Helper()
		return cliTest{binary: binary, root: t.TempDir()}
	}

	// Invalid commands must print the specified error and leave files unchanged.
	t.Run("Errors", func(t *testing.T) {
		cases := []struct {
			name        string
			args        []string
			want        string
			initialized bool
			staged      bool
		}{
			{name: "NoCommand", want: "Please enter a command."},
			{name: "UnknownCommand", args: []string{"unknown"}, want: "No command with that name exists.", initialized: true},
			{name: "InitExtraOperand", args: []string{"init", "extra"}, want: "Incorrect operands."},
			{name: "InitExistingRepository", args: []string{"init"}, want: "A Gitlet version-control system already exists in the current directory.", initialized: true, staged: true},
			{name: "AddMissingOperand", args: []string{"add"}, want: "Incorrect operands.", initialized: true},
			{name: "AddExtraOperand", args: []string{"add", "a.txt", "extra"}, want: "Incorrect operands.", initialized: true, staged: true},
			{name: "AddOutsideRepository", args: []string{"add", "a.txt"}, want: "Not in an initialized Gitlet directory."},
			{name: "AddMissingFile", args: []string{"add", "missing.txt"}, want: "File does not exist.", initialized: true, staged: true},
			{name: "CommitMissingMessage", args: []string{"commit"}, want: "Please enter a commit message.", initialized: true, staged: true},
			{name: "CommitEmptyMessage", args: []string{"commit", ""}, want: "Please enter a commit message.", initialized: true, staged: true},
			{name: "CommitExtraOperand", args: []string{"commit", "message", "extra"}, want: "Incorrect operands.", initialized: true, staged: true},
			{name: "CommitUnquotedMessage", args: []string{"commit", "first", "commit"}, want: "Incorrect operands.", initialized: true, staged: true},
			{name: "CommitOutsideRepository", args: []string{"commit", "message"}, want: "Not in an initialized Gitlet directory."},
			{name: "CommitEmptyStage", args: []string{"commit", "message"}, want: "No changes added to the commit.", initialized: true},
			{name: "LogExtraOperand", args: []string{"log", "extra"}, want: "Incorrect operands.", initialized: true, staged: true},
			{name: "LogOutsideRepository", args: []string{"log"}, want: "Not in an initialized Gitlet directory."},
			{name: "CheckoutMissingOperands", args: []string{"checkout"}, want: "Incorrect operands.", initialized: true},
			{name: "CheckoutMissingFilename", args: []string{"checkout", "--"}, want: "Incorrect operands.", initialized: true},
			{name: "CheckoutWrongSeparator", args: []string{"checkout", "wrong", "a.txt"}, want: "Incorrect operands.", initialized: true, staged: true},
			{name: "CheckoutWrongCommitSeparator", args: []string{"checkout", "id", "wrong", "a.txt"}, want: "Incorrect operands.", initialized: true, staged: true},
			{name: "CheckoutEmptyCommitID", args: []string{"checkout", "", "--", "a.txt"}, want: "Incorrect operands.", initialized: true},
			{name: "CheckoutExtraOperand", args: []string{"checkout", "id", "--", "a.txt", "extra"}, want: "Incorrect operands.", initialized: true, staged: true},
			{name: "CheckoutOutsideRepository", args: []string{"checkout", "--", "a.txt"}, want: "Not in an initialized Gitlet directory."},
			{name: "CheckoutCommitOutsideRepository", args: []string{"checkout", "0000000000000000000000000000000000000000", "--", "a.txt"}, want: "Not in an initialized Gitlet directory."},
			{name: "CheckoutMissingCommit", args: []string{"checkout", "0000000000000000000000000000000000000000", "--", "a.txt"}, want: "No commit with that id exists.", initialized: true, staged: true},
			{name: "CheckoutFileAbsentFromHEAD", args: []string{"checkout", "--", "a.txt"}, want: "File does not exist in that commit.", initialized: true, staged: true},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				cli := newCLI(t)
				// Step 1: Prepare the repository and a working file.
				if tc.initialized {
					cli.run(t, "", "init")
				}
				cli.write(t, "a.txt", "keep this file\n")
				if tc.staged {
					cli.run(t, "", "add", "a.txt")
				}
				before := cli.snapshot(t)

				// Step 2: Run the invalid command and check that nothing changed.
				cli.run(t, tc.want+"\n", tc.args...)
				if !reflect.DeepEqual(before, cli.snapshot(t)) {
					t.Error("rejected command changed repository or working files")
				}
			})
		}
	})

	// Init must create master, an empty initial commit, and an empty stage.
	t.Run("Init", func(t *testing.T) {
		cli := newCLI(t)
		cli.run(t, "", "init")
		if got := cli.read(t, ".gitlet/HEAD"); got != "master" {
			t.Errorf("HEAD = %q, want master", got)
		}
		commit := cli.commit(t, cli.headID(t))
		if commit.Message != "initial commit" || commit.Parent != "" || len(commit.Files) != 0 {
			t.Errorf("initial commit = %+v, want an empty root commit", commit)
		}
		if !commit.Timestamp.Equal(time.Unix(0, 0)) {
			t.Errorf("initial timestamp = %v, want Unix epoch", commit.Timestamp)
		}
		cli.assertEmptyStage(t)
	})

	// Add must replace one staged version without losing other staged files.
	t.Run("AddReplacesStagedSnapshot", func(t *testing.T) {
		cli := newCLI(t)
		cli.run(t, "", "init")
		initialID := cli.headID(t)
		// Step 1: Stage two files in separate processes.
		cli.write(t, "a.txt", "first version\n")
		cli.run(t, "", "add", "a.txt")
		cli.write(t, "b.txt", "keep staged\n")
		cli.run(t, "", "add", "b.txt")
		oldStage := cli.stage(t)

		// Step 2: Edit and add a.txt again, then edit it without adding.
		cli.write(t, "a.txt", "second version\n")
		cli.run(t, "", "add", "a.txt")
		cli.write(t, "a.txt", "not staged\n")
		stage := cli.stage(t)
		if len(stage.Additions) != 2 || len(stage.Removals) != 0 {
			t.Fatalf("stage = %+v, want two additions and no removals", stage)
		}
		if stage.Additions["a.txt"] == oldStage.Additions["a.txt"] {
			t.Error("adding the edited file did not replace its staged version")
		}
		if stage.Additions["b.txt"] != oldStage.Additions["b.txt"] {
			t.Error("adding a.txt changed the staged version of b.txt")
		}
		cli.assertBlob(t, repository.Commit{Files: stage.Additions}, "a.txt", "second version\n")
		cli.assertBlob(t, repository.Commit{Files: stage.Additions}, "b.txt", "keep staged\n")
		if cli.headID(t) != initialID {
			t.Error("add moved the branch pointer")
		}
	})

	// Commit must save staged bytes, advance master, and clear the stage.
	t.Run("CommitStagedSnapshot", func(t *testing.T) {
		cli := newCLI(t)
		cli.run(t, "", "init")
		parentID := cli.headID(t)
		parentPath := filepath.Join(".gitlet", "commits", parentID)
		parentBefore := cli.read(t, parentPath)
		// Step 1: Stage a file, then change the working copy.
		cli.write(t, "a.txt", "staged version\n")
		cli.run(t, "", "add", "a.txt")
		cli.write(t, "a.txt", "working version\n")
		cli.write(t, "untracked.txt", "leave me alone\n")

		// Step 2: Pass the full message as one argument, just like shell quotes.
		cli.run(t, "", "commit", "first commit with spaces")
		id := cli.headID(t)
		if id == parentID {
			t.Fatal("commit did not advance master")
		}
		commit := cli.commit(t, id)
		if commit.Parent != parentID || commit.Message != "first commit with spaces" || len(commit.Files) != 1 {
			t.Errorf("commit = %+v, want the new message, parent, and one file", commit)
		}
		cli.assertBlob(t, commit, "a.txt", "staged version\n")
		cli.assertEmptyStage(t)

		// Step 3: Check that commit did not change old commits or working files.
		for name, want := range map[string]string{
			parentPath:      parentBefore,
			".gitlet/HEAD":  "master",
			"a.txt":         "working version\n",
			"untracked.txt": "leave me alone\n",
		} {
			if got := cli.read(t, name); got != want {
				t.Errorf("%s = %q, want %q", name, got, want)
			}
		}
	})

	// A later commit must retain tracked files and point to the previous commit.
	t.Run("ConsecutiveCommits", func(t *testing.T) {
		cli := newCLI(t)
		cli.run(t, "", "init")
		cli.write(t, "a.txt", "A\n")
		cli.run(t, "", "add", "a.txt")
		cli.run(t, "", "commit", "first")
		firstID := cli.headID(t)
		firstPath := filepath.Join(".gitlet", "commits", firstID)
		firstBefore := cli.read(t, firstPath)

		// Add a different file and commit in another process.
		cli.write(t, "b.txt", "B\n")
		cli.run(t, "", "add", "b.txt")
		cli.run(t, "", "commit", "second")
		secondID := cli.headID(t)
		commit := cli.commit(t, secondID)
		if secondID == firstID || commit.Parent != firstID || commit.Message != "second" || len(commit.Files) != 2 {
			t.Errorf("second commit = %+v, want a new child tracking both files", commit)
		}
		cli.assertBlob(t, commit, "a.txt", "A\n")
		cli.assertBlob(t, commit, "b.txt", "B\n")
		cli.assertEmptyStage(t)
		if cli.read(t, firstPath) != firstBefore {
			t.Error("second commit changed the first commit")
		}
	})

	// Log must print the full history with authors and leave all files unchanged.
	t.Run("LogHistory", func(t *testing.T) {
		// Use the same timezone in the test process and the CLI subprocesses.
		t.Setenv("TZ", "UTC")
		cli := newCLI(t)
		cli.run(t, "", "init")
		initialID := cli.headID(t)
		initial := cli.commit(t, initialID)

		// Step 1: Create two commits through the real CLI.
		cli.write(t, "a.txt", "A\n")
		cli.run(t, "", "add", "a.txt")
		cli.run(t, "", "commit", "first commit with spaces")
		firstID := cli.headID(t)
		first := cli.commit(t, firstID)
		cli.write(t, "b.txt", "B\n")
		cli.run(t, "", "add", "b.txt")
		cli.run(t, "", "commit", "second commit")
		secondID := cli.headID(t)
		second := cli.commit(t, secondID)

		// Step 2: Leave staged and working changes that log must not alter.
		cli.write(t, "a.txt", "staged edit\n")
		cli.run(t, "", "add", "a.txt")
		cli.write(t, "a.txt", "working edit\n")
		cli.write(t, "untracked.txt", "untracked\n")
		before := cli.snapshot(t)

		// Step 3: Compare exact output, including blank authors and final newlines.
		entry := func(id string, commit repository.Commit) string {
			date := commit.Timestamp.UTC().Format("Mon Jan 2 15:04:05 2006 -0700")
			return fmt.Sprintf("===\ncommit %s\nAuthor: %s\nDate: %s\n%s\n\n", id, commit.Author, date, commit.Message)
		}
		want := entry(secondID, second) + entry(firstID, first) + entry(initialID, initial)
		cli.run(t, want, "log")
		if !reflect.DeepEqual(before, cli.snapshot(t)) {
			t.Error("log changed repository or working files")
		}
	})

	// Restore a modified or deleted file from HEAD without changing other state.
	t.Run("CheckoutFromHEAD", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			deleted bool
		}{
			{"ModifiedFile", false},
			{"DeletedFile", true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				cli := newCLI(t)
				cli.run(t, "", "init")
				cli.write(t, "a.txt", "committed version\n")
				cli.run(t, "", "add", "a.txt")
				cli.run(t, "", "commit", "save a")

				// Step 1: Stage a new version, then edit or delete the working file.
				cli.write(t, "a.txt", "staged version\n")
				cli.run(t, "", "add", "a.txt")
				if tc.deleted {
					if err := os.Remove(filepath.Join(cli.root, "a.txt")); err != nil {
						t.Fatal(err)
					}
				} else {
					cli.write(t, "a.txt", "working version\n")
				}
				cli.write(t, "other.txt", "keep this file\n")
				before := cli.snapshot(t)

				// Step 2: Only the selected working file should change.
				cli.run(t, "", "checkout", "--", "a.txt")
				before["a.txt"] = "committed version\n"
				if !reflect.DeepEqual(before, cli.snapshot(t)) {
					t.Error("checkout did not restore only a.txt or changed repository state")
				}
			})
		}
	})

	// An explicit commit ID restores its version without moving the current branch.
	t.Run("CheckoutFromOlderCommit", func(t *testing.T) {
		cli := newCLI(t)
		cli.run(t, "", "init")
		initialID := cli.headID(t)
		cli.write(t, "a.txt", "first version\n")
		cli.run(t, "", "add", "a.txt")
		cli.run(t, "", "commit", "first")
		firstID := cli.headID(t)
		cli.write(t, "a.txt", "second version\n")
		cli.run(t, "", "add", "a.txt")
		cli.run(t, "", "commit", "second")

		// Step 1: Keep staged and working changes before restoring an older version.
		cli.write(t, "a.txt", "staged version\n")
		cli.run(t, "", "add", "a.txt")
		cli.write(t, "a.txt", "working version\n")
		cli.write(t, "other.txt", "keep this file\n")
		before := cli.snapshot(t)
		cli.run(t, "", "checkout", firstID, "--", "a.txt")
		before["a.txt"] = "first version\n"
		if !reflect.DeepEqual(before, cli.snapshot(t)) {
			t.Error("checkout changed files or repository state beyond the selected file")
		}

		// Step 2: The initial commit has no a.txt; failure must change nothing.
		before = cli.snapshot(t)
		cli.run(t, "File does not exist in that commit.\n", "checkout", initialID, "--", "a.txt")
		if !reflect.DeepEqual(before, cli.snapshot(t)) {
			t.Error("failed checkout changed repository or working files")
		}
	})

	// Deleting the working file after add must not delete its staged contents.
	t.Run("CommitAfterWorkingFileDeleted", func(t *testing.T) {
		cli := newCLI(t)
		cli.run(t, "", "init")
		cli.write(t, "a.txt", "saved before deletion\n")
		cli.run(t, "", "add", "a.txt")
		if err := os.Remove(filepath.Join(cli.root, "a.txt")); err != nil {
			t.Fatal(err)
		}
		cli.run(t, "", "commit", "save deleted working file")
		cli.assertBlob(t, cli.commit(t, cli.headID(t)), "a.txt", "saved before deletion\n")
		cli.assertEmptyStage(t)
		if _, err := os.Stat(filepath.Join(cli.root, "a.txt")); !os.IsNotExist(err) {
			t.Errorf("commit restored the working file or stat failed: %v", err)
		}
	})

	// Restoring HEAD contents and adding again must cancel a staged edit.
	t.Run("AddMatchingHEADCancelsStagedEdit", func(t *testing.T) {
		cli := newCLI(t)
		cli.run(t, "", "init")
		cli.write(t, "a.txt", "original\n")
		cli.run(t, "", "add", "a.txt")
		cli.run(t, "", "commit", "original version")

		// Step 1: Stage an edit, then add the original contents again.
		cli.write(t, "a.txt", "edited\n")
		cli.run(t, "", "add", "a.txt")
		if _, exists := cli.stage(t).Additions["a.txt"]; !exists {
			t.Fatal("edited file was not staged")
		}
		cli.write(t, "a.txt", "original\n")
		cli.run(t, "", "add", "a.txt")
		cli.assertEmptyStage(t)

		// Step 2: Reject the empty commit without changing any files.
		before := cli.snapshot(t)
		cli.run(t, "No changes added to the commit.\n", "commit", "no changes")
		if !reflect.DeepEqual(before, cli.snapshot(t)) {
			t.Error("empty commit changed repository or working files")
		}
	})
}
