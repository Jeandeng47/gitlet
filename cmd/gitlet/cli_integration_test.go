package main_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Run the real CLI in an isolated temporary working directory.
type cliTest struct {
	binary string
	root   string
}

func buildCLI(t *testing.T) string {
	t.Helper()
	name := "gitlet"
	if os.PathSeparator == '\\' {
		name += ".exe"
	}
	binary := filepath.Join(t.TempDir(), name)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "build", "-o", binary, ".")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	return binary
}

// Every command starts a new process, so later commands must read saved state.
func (cli cliTest) run(t *testing.T, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, cli.binary, args...)
	cmd.Dir = cli.root
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("gitlet %q: %v\nstdout: %s\nstderr: %s", args, err, stdout.String(), stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("gitlet %q: unexpected stderr %q", args, stderr.String())
	}
	return stdout.String()
}

func (cli cliTest) expect(t *testing.T, want string, args ...string) {
	t.Helper()
	if got := cli.run(t, args...); got != want {
		t.Fatalf("gitlet %q: stdout = %q, want %q", args, got, want)
	}
}

func (cli cliTest) write(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(cli.root, name), []byte(content), 0644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func (cli cliTest) assertFile(t *testing.T, name, want string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(cli.root, name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	if string(data) != want {
		t.Fatalf("%s = %q, want %q", name, data, want)
	}
}

func (cli cliTest) assertMissingFile(t *testing.T, name string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(cli.root, name)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("%s: error = %v, want file not found", name, err)
	}
}

// Read IDs from CLI output for later checkout commands.
// Unit tests cover exact dates, authors, and entry formatting.
func (cli cliTest) history(t *testing.T, messages ...string) []string {
	t.Helper()
	output := cli.run(t, "log")
	if !strings.HasPrefix(output, "===\n") {
		t.Fatalf("log has no commit entries: %q", output)
	}
	entries := strings.Split(output, "===\n")[1:]
	if len(entries) != len(messages) {
		t.Fatalf("log has %d entries, want %d: %q", len(entries), len(messages), output)
	}
	ids := make([]string, len(entries))
	for i, entry := range entries {
		lines := strings.Split(strings.TrimSpace(entry), "\n")
		if !strings.HasPrefix(lines[0], "commit ") || lines[len(lines)-1] != messages[i] {
			t.Fatalf("log entry %d = %q, want message %q", i, entry, messages[i])
		}
		ids[i] = strings.TrimPrefix(lines[0], "commit ")
		if len(ids[i]) != 40 {
			t.Fatalf("log commit ID = %q, want a full ID usable by checkout", ids[i])
		}
	}
	return ids
}

// Exercise all supported commands in one continuous workflow.
func TestCLIIntegration(t *testing.T) {
	cli := cliTest{binary: buildCLI(t), root: t.TempDir()}

	// Step 1: Initialize and save two versions in separate CLI processes.
	cli.expect(t, "", "init")
	for _, version := range []string{"first", "second"} {
		cli.write(t, "a.txt", version+" version\n")
		cli.expect(t, "", "add", "a.txt")
		cli.expect(t, "", "commit", version+" commit with spaces")
	}
	messages := []string{"second commit with spaces", "first commit with spaces", "initial commit"}
	ids := cli.history(t, messages...)

	// Step 2: Use an ID from log to restore the older version, then restore HEAD.
	cli.expect(t, "", "checkout", ids[1], "--", "a.txt")
	cli.assertFile(t, "a.txt", "first version\n")
	cli.expect(t, "", "checkout", "--", "a.txt")
	cli.assertFile(t, "a.txt", "second version\n")

	// Step 3: Stage a third version, then checkout must change only the working copy.
	cli.write(t, "a.txt", "third version\n")
	cli.expect(t, "", "add", "a.txt")
	cli.expect(t, "", "checkout", "--", "a.txt")
	cli.assertFile(t, "a.txt", "second version\n")

	// Step 4: Commit without another add and recover the third version from HEAD.
	cli.expect(t, "", "commit", "third commit with spaces")
	cli.assertFile(t, "a.txt", "second version\n")
	cli.expect(t, "", "checkout", "--", "a.txt")
	cli.assertFile(t, "a.txt", "third version\n")

	// Step 5: The new commit must retain all earlier history and commit IDs.
	finalIDs := cli.history(t, append([]string{"third commit with spaces"}, messages...)...)
	if !reflect.DeepEqual(ids, finalIDs[1:]) {
		t.Error("workflow changed earlier commit history")
	}

	// Step 6: Remove the tracked file and save the deletion in a new commit.
	cli.expect(t, "", "rm", "a.txt")
	cli.assertMissingFile(t, "a.txt")
	cli.expect(t, "", "commit", "remove a.txt")
	cli.expect(t, "File does not exist in that commit.\n", "checkout", "--", "a.txt")
	cli.assertMissingFile(t, "a.txt")
	removalIDs := cli.history(t, append([]string{"remove a.txt", "third commit with spaces"}, messages...)...)
	if !reflect.DeepEqual(finalIDs, removalIDs[1:]) {
		t.Error("removal changed earlier commit history")
	}

	// Step 7: Restore the file from its last version before the deletion.
	cli.expect(t, "", "checkout", finalIDs[0], "--", "a.txt")
	cli.assertFile(t, "a.txt", "third version\n")
}
