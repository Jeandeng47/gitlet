package repository

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestInitCreatesBlobsDirectory(t *testing.T) {
	root := setupTestRepository(t)
	info, err := os.Stat(filepath.Join(root, ".gitlet", "blobs"))
	if err != nil {
		t.Fatalf("stat blobs: %v", err)
	}
	if !info.IsDir() {
		t.Fatal("blobs must be a directory")
	}
}

func TestSaveAndLoadBlob(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"text", []byte("hello, Gitlet\n")},
		{"empty", []byte{}},
		{"binary", []byte{0, 255, 128, 10, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := setupTestRepository(t)
			id, err := saveBlob(root, tc.data)
			if err != nil {
				t.Fatalf("saveBlob: %v", err)
			}

			hash := sha1.Sum(tc.data)
			wantID := hex.EncodeToString(hash[:])
			if id != wantID {
				t.Fatalf("blob ID = %q, want %q", id, wantID)
			}

			stored, err := os.ReadFile(filepath.Join(root, ".gitlet", "blobs", id))
			if err != nil {
				t.Fatalf("read stored blob: %v", err)
			}
			if !bytes.Equal(stored, tc.data) {
				t.Errorf("stored bytes = %v, want %v", stored, tc.data)
			}

			got, err := loadBlob(root, id)
			if err != nil {
				t.Fatalf("loadBlob: %v", err)
			}
			if !bytes.Equal(got, tc.data) {
				t.Errorf("loaded bytes = %v, want %v", got, tc.data)
			}
		})
	}
}

func TestSaveBlobContentIdentity(t *testing.T) {
	root := setupTestRepository(t)
	save := func(data string) string {
		t.Helper()
		id, err := saveBlob(root, []byte(data))
		if err != nil {
			t.Fatalf("saveBlob: %v", err)
		}
		return id
	}

	first := save("first version")
	repeated := save("first version")
	second := save("second version")

	if first != repeated {
		t.Errorf("same content produced different IDs: %q, %q", first, repeated)
	}
	if first == second {
		t.Error("different contents produced the same ID")
	}
	entries, err := os.ReadDir(filepath.Join(root, ".gitlet", "blobs"))
	if err != nil {
		t.Fatalf("read blobs directory: %v", err)
	}
	if len(entries) != 2 {
		t.Errorf("blob count = %d, want 2", len(entries))
	}
	
	got, err := loadBlob(root, first)
	if err != nil {
		t.Fatalf("load first blob: %v", err)
	}
	if !bytes.Equal(got, []byte("first version")) {
		t.Errorf("original blob changed: %q", got)
	}
}

func TestLoadBlobMissingFile(t *testing.T) {
	root := setupTestRepository(t)
	_, err := loadBlob(root, "0000000000000000000000000000000000000000")
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("error = %v, want file not found", err)
	}
}

func TestSaveBlobWithoutDirectory(t *testing.T) {
	root := t.TempDir()
	id, err := saveBlob(root, []byte("content"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("error = %v, want file not found", err)
	}
	if id != "" {
		t.Errorf("ID = %q on failure, want empty", id)
	}
}
