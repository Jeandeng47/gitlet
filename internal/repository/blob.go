package repository

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
)

func saveBlob(root string, data []byte) (string, error) {
	hashed := sha1.Sum(data)
	blobRef := hex.EncodeToString(hashed[:])
	
	filePath := filepath.Join(root, ".gitlet", "blobs", blobRef)
	if err := os.WriteFile(filePath, data, 0644); err != nil {
		return "", fmt.Errorf("Failed to save blob: %w", err)
	}
	return blobRef, nil
}

func loadBlob(root string, blobID string) ([]byte, error) {
	filePath := filepath.Join(root, ".gitlet", "blobs", blobID)
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("Failed to load blob: %w", err)
	}
	return data, nil
}