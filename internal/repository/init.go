package repository

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// gitlet file structure
// .gitlet/
// ├── commits/
// │   └── <init commit ID>  -> file
// ├── blobs/
// ├── refs/
// │   └── heads/
// │       └── master -> file
// ├── index -> file
// └── HEAD -> file

func createDir(path string) error {
	if err := os.MkdirAll(path, 0755); err != nil {
		return fmt.Errorf("create directory %q: %w", path, err)
	}
	return nil
}

func writeFile(path string, data []byte) error {
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("write file %q: %w", path, err)
	}
	return nil
}

// root: path of current directory
func Init(root string) error {
	gitDir := filepath.Join(root, ".gitlet")

	// check existence of .gitlet
	_, err := os.Stat(gitDir)
	if err == nil {
		return errors.New("A Gitlet version-control system already exists in the current directory.")
	}
	if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("check gitlet directory: %w", err)
	}

	// create .gitlet/commits and .gitlet/refs/heads
	commitsDir := filepath.Join(gitDir, "commits")
	headsDir := filepath.Join(gitDir, "refs", "heads")
	blobsDir := filepath.Join(gitDir, "blobs")
	for _, dir := range []string{commitsDir, headsDir, blobsDir} {
		if err := createDir(dir); err != nil {
			return err
		}
	}

	// create initial commit and save to .gitlet/commits
	commit := &Commit{
		Timestamp: time.Unix(0, 0).UTC(),
		Author:    "",
		Message:   "initial commit",
		Files:     make(map[string]string),
		Parent:    "",
	}
	commitRef, err := saveCommit(root, commit)
	if err != nil {
		return fmt.Errorf("save initial commit: %w", err)
	}

	// write commitRef to master file
	masterFile := filepath.Join(headsDir, "master")
	if err := writeFile(masterFile, []byte(commitRef)); err != nil {
		return err
	}

	// write master to HEAD file
	headFile := filepath.Join(gitDir, "HEAD")
	if err := writeFile(headFile, []byte("master")); err != nil {
		return err
	}

	// write changes to index file
	if err := saveStage(root, newStage()); err != nil {
		return err
	}
	return nil
}
