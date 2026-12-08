package storage

import (
	"os"
	"testing"
)

func TestMemoryDisk(t *testing.T) {
	disk := NewMemoryDisk()
	if err := disk.Put("docs/readme.txt", []byte("hello")); err != nil {
		t.Fatal(err)
	}
	if !disk.Exists("docs/readme.txt") {
		t.Fatal("expected the file to exist")
	}
	data, err := disk.Get("docs/readme.txt")
	if err != nil || string(data) != "hello" {
		t.Fatalf("unexpected contents %q (%v)", data, err)
	}
	if size, err := disk.Size("docs/readme.txt"); err != nil || size != 5 {
		t.Fatalf("unexpected size %d (%v)", size, err)
	}
	files, err := disk.Files("docs")
	if err != nil || len(files) != 1 {
		t.Fatalf("unexpected files %v (%v)", files, err)
	}
	if err := disk.Delete("docs/readme.txt"); err != nil {
		t.Fatal(err)
	}
	if disk.Exists("docs/readme.txt") {
		t.Fatal("expected the file to be deleted")
	}
}

func TestLocalDisk(t *testing.T) {
	root := t.TempDir()
	disk := NewLocalDisk(root, "/storage")
	if err := disk.Put("avatars/1.txt", []byte("avatar")); err != nil {
		t.Fatal(err)
	}
	data, err := disk.Get("avatars/1.txt")
	if err != nil || string(data) != "avatar" {
		t.Fatalf("unexpected contents %q (%v)", data, err)
	}
	url := disk.URL("avatars/1.txt")
	if url != "/storage/avatars/1.txt" {
		t.Fatalf("unexpected url %q", url)
	}
	if err := disk.Delete("avatars/1.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(root + "/avatars/1.txt"); !os.IsNotExist(err) {
		t.Fatalf("expected the file to be removed, err=%v", err)
	}
}

func TestLocalDiskNormalizesTraversal(t *testing.T) {
	parent := t.TempDir()
	root := parent + "/storage"
	disk := NewLocalDisk(root, "")
	if err := disk.Put("../escape.txt", []byte("safe")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(parent + "/escape.txt"); !os.IsNotExist(err) {
		t.Fatalf("expected the write to stay inside the root, err=%v", err)
	}
	if data, err := disk.Get("escape.txt"); err != nil || string(data) != "safe" {
		t.Fatalf("expected the normalized file, got %q (%v)", data, err)
	}
}

func TestManagerDrivers(t *testing.T) {
	manager, err := NewManager("memory", "", "", S3Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.PutString("a.txt", "a"); err != nil {
		t.Fatal(err)
	}
	if !manager.Exists("a.txt") {
		t.Fatal("expected the file to exist")
	}

	if _, err := NewManager("unknown", "", "", S3Options{}); err == nil {
		t.Fatal("expected an unsupported driver error")
	}
}
