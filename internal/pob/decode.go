package pob

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"fmt"
	"io"
	"strings"
)

// Decode takes a PoB export string (URL-safe base64 encoded, zlib compressed)
// and returns the raw XML string.
func Decode(pobCode string) (string, error) {
	// Trim whitespace
	pobCode = strings.TrimSpace(pobCode)

	// Handle pobb.in or pastebin URLs — extract just the code part
	// For now we expect raw codes; URL fetching can be added later.

	// Convert from URL-safe base64 to standard base64
	b64 := strings.ReplaceAll(pobCode, "-", "+")
	b64 = strings.ReplaceAll(b64, "_", "/")

	// Add padding if necessary
	switch len(b64) % 4 {
	case 2:
		b64 += "=="
	case 3:
		b64 += "="
	}

	// Base64 decode
	compressed, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return "", fmt.Errorf("base64 decode failed: %w", err)
	}

	// Zlib decompress
	reader, err := zlib.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return "", fmt.Errorf("zlib init failed: %w", err)
	}
	defer reader.Close()

	decompressed, err := io.ReadAll(reader)
	if err != nil {
		return "", fmt.Errorf("zlib decompress failed: %w", err)
	}

	return string(decompressed), nil
}
