package repository

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type Stage struct {
	Additions map[string]string `json:"additions"`
	Removals  map[string]bool   `json:"removals"`
}

func newStage() *Stage {
	stage := &Stage{
		Additions: make(map[string]string),
		Removals:  make(map[string]bool),
	}
	return stage
}

func saveStage(root string, stage *Stage) error {
	data, err := json.Marshal(stage)
	if err != nil {
		return fmt.Errorf("Failed to encode stage: %w", err)
	}

	filePath := filepath.Join(root, ".gitlet", "index")
	if err := os.WriteFile(filePath, data, 0644); err != nil {
		return fmt.Errorf("Failed to write stage: %w", err)
	}
	return nil
}

func loadStage(root string) (*Stage, error) {
	filePath := filepath.Join(root, ".gitlet", "index")
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("Failed to load stage: %w", err)
	}

	var stage Stage
	err = json.Unmarshal(data, &stage)
	if err != nil {
		return nil, fmt.Errorf("Failed to decode stage: %w", err)
	}
	return &stage, nil
}
