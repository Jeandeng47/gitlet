package repository

import (
	"fmt"
	"strings"
)

func Log(root string) (string, error) {
	// 1. Check that the repository exists.
	if err := checkInitialized(root); err != nil {
		return "", err
	}

	// 2. Start at the current branch's head commit.
	currCommitID, err := headCommitID(root)
	if err != nil {
		return "", fmt.Errorf("Failed to read current commit ID: %w", err)
	}

	// 3. Follow parent IDs and build the log from newest to oldest.
	var output strings.Builder
	for currCommitID != "" {
		currCommit, err := loadCommit(root, currCommitID)
		if err != nil {
			return "", fmt.Errorf("Failed to load current commit %s: %w", currCommitID, err)
		}
		output.WriteString("===\n")
		output.WriteString("commit " + currCommitID + "\n")
		output.WriteString("Author: " + currCommit.Author + "\n")
		output.WriteString("Date: " + currCommit.Timestamp.Local().Format("Mon Jan 2 15:04:05 2006 -0700") + "\n")
		output.WriteString(currCommit.Message + "\n\n")

		currCommitID = currCommit.Parent
	}

	return output.String(), nil
}
