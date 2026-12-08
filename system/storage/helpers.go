package storage

import (
	"crypto/rand"
	"encoding/hex"
	"mime"
	"path/filepath"
)

func randomToken(length int) string {
	buffer := make([]byte, length)
	if _, err := rand.Read(buffer); err != nil {
		return "0000000000000000"
	}
	return hex.EncodeToString(buffer[:length/2+1])[:length]
}

func mimeTypeByExtension(extension string) string {
	return mime.TypeByExtension(extension)
}

var _ = filepath.Ext
