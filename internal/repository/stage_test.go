package repository

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Check map availability, length, key-value
func compareStageMap[V comparable](t *testing.T, field string, expected, actual map[string]V) {
	t.Helper()
	if actual == nil {
		t.Fatalf("%s is nil, want initialized map", field)
	}
	if len(actual) != len(expected) {
		t.Errorf("%s length = %d, want %d", field, len(actual), len(expected))
	}
	for key, want := range expected {
		got, ok := actual[key]
		if !ok {
			t.Errorf("%s missing key %q", field, key)
		} else if got != want {
			t.Errorf("%s[%q] = %v, want %v", field, key, got, want)
		}
	}
}

func compareStages(t *testing.T, expected, actual *Stage) {
	t.Helper()
	if expected == nil || actual == nil {
		t.Fatalf("compareStages requires non-nil stages: expected=%v, actual=%v", expected, actual)
	}
	compareStageMap(t, "Additions", expected.Additions, actual.Additions)
	compareStageMap(t, "Removals", expected.Removals, actual.Removals)
}

func TestInitEmptyStage(t *testing.T) {
	root := setupTestRepository(t)
	stage, err := loadStage(root)
	if err != nil {
		t.Fatalf("loadStage after Init: %v", err)
	}

	compareStages(t, &Stage{
		Additions: map[string]string{},
		Removals:  map[string]bool{},
	}, stage)

	stage.Additions["a.txt"] = "blob-a"
	stage.Removals["b.txt"] = true

	compareStages(t, &Stage{
		Additions: map[string]string{"a.txt": "blob-a"},
		Removals:  map[string]bool{"b.txt": true},
	}, stage)
}

func TestSaveAndLoadStage(t *testing.T) {
	root := setupTestRepository(t)
	stage := newStage()
	stage.Additions["a.txt"] = "blob-a"
	stage.Additions["b.txt"] = "blob-b"
	stage.Removals["old.txt"] = true

	err := saveStage(root, stage)
	if err != nil {
		t.Fatalf("Save stage: %v", err)
	}

	restoredStage, err := loadStage(root)
	if err != nil {
		t.Fatalf("Load stage: %v", err)
	}
	compareStages(t, stage, restoredStage)
}

func TestSaveEmptyStageClearsEntries(t *testing.T) {
	root := setupTestRepository(t)
	stage := newStage()
	stage.Additions["a.txt"] = "blob-a"
	stage.Removals["old.txt"] = true
	err := saveStage(root, stage)
	if err != nil {
		t.Fatalf("Save stage: %v", err)
	}

	emptyStage := newStage()
	err = saveStage(root, emptyStage)
	if err != nil {
		t.Fatalf("Save empty stage: %v", err)
	}

	restoredStage, err := loadStage(root)
	if err != nil {
		t.Fatalf("Load stage: %v", err)
	}

	compareStages(t, emptyStage, restoredStage)
}

func TestLoadStageMissingFile(t *testing.T) {
	root := setupTestRepository(t)
	filePath := filepath.Join(root, ".gitlet", "index")
	if err := os.Remove(filePath); err != nil {
		t.Fatalf("remove index: %v", err)
	}

	stage, err := loadStage(root)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("loadStage error = %v, want file not found", err)
	}
	if stage != nil {
		t.Errorf("stage = %+v, want nil", stage)
	}
}

func TestLoadStageInvalidJSON(t *testing.T) {
	root := setupTestRepository(t)
	filePath := filepath.Join(root, ".gitlet", "index")
	if err := os.WriteFile(filePath, []byte("invalid json"), 0644); err != nil {
		t.Fatalf("write invalid index: %v", err)
	}

	stage, err := loadStage(root)
	var syntaxErr *json.SyntaxError
	if !errors.As(err, &syntaxErr) {
		t.Fatalf("loadStage error = %v, want JSON syntax error", err)
	}
	if stage != nil {
		t.Errorf("stage = %+v, want nil", stage)
	}
}
