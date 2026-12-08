// Package storage provides local, in-memory, and S3-compatible file storage.
package storage

import (
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Options controls write metadata.
type Options struct {
	ContentType string
	Visibility  string
	Metadata    map[string]string
}

// Disk is a storage backend.
type Disk interface {
	Put(path string, contents []byte, options ...Options) error
	PutFile(directory string, file *multipart.FileHeader, options ...Options) (string, error)
	Get(path string) ([]byte, error)
	Exists(path string) bool
	Delete(path string) error
	Size(path string) (int64, error)
	URL(path string) string
	Files(directory string) ([]string, error)
}

// Manager exposes the configured disk.
type Manager struct {
	disk Disk
}

// NewManager builds a storage manager for the configured driver.
func NewManager(driver, path, urlPrefix string, s3 S3Options) (*Manager, error) {
	switch driver {
	case "local", "":
		return &Manager{disk: NewLocalDisk(path, urlPrefix)}, nil
	case "memory":
		return &Manager{disk: NewMemoryDisk()}, nil
	case "s3":
		return &Manager{disk: NewS3Disk(s3)}, nil
	default:
		return nil, fmt.Errorf("unsupported storage disk %q", driver)
	}
}

// Disk returns the configured disk.
func (m *Manager) Disk() Disk { return m.disk }

// Put writes bytes.
func (m *Manager) Put(path string, contents []byte, options ...Options) error {
	return m.disk.Put(path, contents, options...)
}

// PutString writes a string.
func (m *Manager) PutString(path, contents string, options ...Options) error {
	return m.disk.Put(path, []byte(contents), options...)
}

// PutFile stores an uploaded file under a generated name and returns its path.
func (m *Manager) PutFile(directory string, file *multipart.FileHeader, options ...Options) (string, error) {
	return m.disk.PutFile(directory, file, options...)
}

// Get reads a file.
func (m *Manager) Get(path string) ([]byte, error) { return m.disk.Get(path) }

// Exists reports whether a file exists.
func (m *Manager) Exists(path string) bool { return m.disk.Exists(path) }

// Delete removes a file.
func (m *Manager) Delete(path string) error { return m.disk.Delete(path) }

// Size returns the file size.
func (m *Manager) Size(path string) (int64, error) { return m.disk.Size(path) }

// URL returns a public URL for a path.
func (m *Manager) URL(path string) string { return m.disk.URL(path) }

// Files lists files below a directory.
func (m *Manager) Files(directory string) ([]string, error) { return m.disk.Files(directory) }

// -----------------------------------------------------------------------------
// Local disk
// -----------------------------------------------------------------------------

// LocalDisk stores files under a root directory.
type LocalDisk struct {
	root      string
	urlPrefix string
}

// NewLocalDisk creates a local disk.
func NewLocalDisk(root, urlPrefix string) *LocalDisk {
	if root == "" {
		root = "storage/app"
	}
	_ = os.MkdirAll(root, 0o755)
	return &LocalDisk{root: root, urlPrefix: strings.TrimRight(urlPrefix, "/")}
}

func (d *LocalDisk) resolve(path string) (string, error) {
	clean := filepath.Clean("/" + strings.ReplaceAll(path, "\\", "/"))
	full := filepath.Join(d.root, clean)
	absoluteRoot, err := filepath.Abs(d.root)
	if err != nil {
		return "", err
	}
	absoluteFile, err := filepath.Abs(full)
	if err != nil {
		return "", err
	}
	if absoluteFile != absoluteRoot && !strings.HasPrefix(absoluteFile, absoluteRoot+string(os.PathSeparator)) {
		return "", errors.New("path escapes the storage root")
	}
	return absoluteFile, nil
}

func (d *LocalDisk) Put(path string, contents []byte, options ...Options) error {
	full, err := d.resolve(path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	return os.WriteFile(full, contents, 0o644)
}

func (d *LocalDisk) PutFile(directory string, file *multipart.FileHeader, options ...Options) (string, error) {
	if file == nil {
		return "", errors.New("nil uploaded file")
	}
	source, err := file.Open()
	if err != nil {
		return "", err
	}
	defer source.Close()
	data, err := io.ReadAll(source)
	if err != nil {
		return "", err
	}
	path := filepath.ToSlash(filepath.Join(directory, GeneratedName(file.Filename)))
	if err := d.Put(path, data, options...); err != nil {
		return "", err
	}
	return path, nil
}

func (d *LocalDisk) Get(path string) ([]byte, error) {
	full, err := d.resolve(path)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(full)
}

func (d *LocalDisk) Exists(path string) bool {
	full, err := d.resolve(path)
	if err != nil {
		return false
	}
	info, err := os.Stat(full)
	return err == nil && !info.IsDir()
}

func (d *LocalDisk) Delete(path string) error {
	full, err := d.resolve(path)
	if err != nil {
		return err
	}
	return os.Remove(full)
}

func (d *LocalDisk) Size(path string) (int64, error) {
	full, err := d.resolve(path)
	if err != nil {
		return 0, err
	}
	info, err := os.Stat(full)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

func (d *LocalDisk) URL(path string) string {
	path = strings.TrimLeft(filepath.ToSlash(path), "/")
	if d.urlPrefix == "" {
		return "/" + path
	}
	return d.urlPrefix + "/" + path
}

func (d *LocalDisk) Files(directory string) ([]string, error) {
	full, err := d.resolve(directory)
	if err != nil {
		return nil, err
	}
	files := []string{}
	err = filepath.Walk(full, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		relative, err := filepath.Rel(d.root, path)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(relative))
		return nil
	})
	sort.Strings(files)
	return files, err
}

// -----------------------------------------------------------------------------
// Memory disk
// -----------------------------------------------------------------------------

// MemoryDisk keeps files in memory (useful for tests).
type MemoryDisk struct {
	files map[string][]byte
}

// NewMemoryDisk creates an empty memory disk.
func NewMemoryDisk() *MemoryDisk { return &MemoryDisk{files: map[string][]byte{}} }

func (d *MemoryDisk) Put(path string, contents []byte, options ...Options) error {
	d.files[strings.TrimLeft(path, "/")] = append([]byte{}, contents...)
	return nil
}

func (d *MemoryDisk) PutFile(directory string, file *multipart.FileHeader, options ...Options) (string, error) {
	if file == nil {
		return "", errors.New("nil uploaded file")
	}
	source, err := file.Open()
	if err != nil {
		return "", err
	}
	defer source.Close()
	data, err := io.ReadAll(source)
	if err != nil {
		return "", err
	}
	path := filepath.ToSlash(filepath.Join(directory, GeneratedName(file.Filename)))
	return path, d.Put(path, data, options...)
}

func (d *MemoryDisk) Get(path string) ([]byte, error) {
	data, ok := d.files[strings.TrimLeft(path, "/")]
	if !ok {
		return nil, os.ErrNotExist
	}
	return append([]byte{}, data...), nil
}

func (d *MemoryDisk) Exists(path string) bool {
	_, ok := d.files[strings.TrimLeft(path, "/")]
	return ok
}

func (d *MemoryDisk) Delete(path string) error {
	delete(d.files, strings.TrimLeft(path, "/"))
	return nil
}

func (d *MemoryDisk) Size(path string) (int64, error) {
	data, ok := d.files[strings.TrimLeft(path, "/")]
	if !ok {
		return 0, os.ErrNotExist
	}
	return int64(len(data)), nil
}

func (d *MemoryDisk) URL(path string) string { return "/" + strings.TrimLeft(path, "/") }

func (d *MemoryDisk) Files(directory string) ([]string, error) {
	prefix := strings.TrimLeft(directory, "/")
	files := []string{}
	for path := range d.files {
		if prefix == "" || strings.HasPrefix(path, prefix+"/") {
			files = append(files, path)
		}
	}
	sort.Strings(files)
	return files, nil
}

// GeneratedName builds a unique storage filename preserving the extension.
func GeneratedName(original string) string {
	extension := strings.ToLower(filepath.Ext(original))
	base := strings.TrimSuffix(filepath.Base(original), extension)
	base = sanitize(base)
	if base == "" {
		base = "file"
	}
	if len(base) > 40 {
		base = base[:40]
	}
	return base + "-" + randomToken(16) + extension
}

func sanitize(value string) string {
	var builder strings.Builder
	for _, character := range value {
		if (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z') || (character >= '0' && character <= '9') || character == '-' || character == '_' {
			builder.WriteRune(character)
		}
	}
	return builder.String()
}
