package archive

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestADirectoryComesBackAsItWas(t *testing.T) {
	src := t.TempDir()
	_ = os.MkdirAll(filepath.Join(src, "a", "b"), 0o755)
	_ = os.MkdirAll(filepath.Join(src, "empty"), 0o755)
	_ = os.WriteFile(filepath.Join(src, "a", "b", "file.txt"), []byte("hello"), 0o644)
	_ = os.WriteFile(filepath.Join(src, "run.sh"), []byte("#!/bin/sh\n"), 0o755)
	_ = os.Symlink("a/b/file.txt", filepath.Join(src, "link"))

	var buf bytes.Buffer
	if err := Pack(src, &buf, 1<<20); err != nil {
		t.Fatalf("Pack: %v", err)
	}
	dst := t.TempDir()
	if err := Unpack(&buf, dst); err != nil {
		t.Fatalf("Unpack: %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(dst, "a", "b", "file.txt")); string(data) != "hello" {
		t.Errorf("file = %q", data)
	}
	if info, err := os.Stat(filepath.Join(dst, "run.sh")); err != nil || info.Mode().Perm()&0o100 == 0 {
		t.Errorf("run.sh is no longer executable: %v, %v", info, err)
	}
	if target, _ := os.Readlink(filepath.Join(dst, "link")); target != "a/b/file.txt" {
		t.Errorf("link = %q", target)
	}
	if info, err := os.Stat(filepath.Join(dst, "empty")); err != nil || !info.IsDir() {
		t.Errorf("the empty directory is missing: %v", err)
	}

	if err := Pack(src, &bytes.Buffer{}, 10); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a directory over the limit = %v", err)
	}
}

func TestAnArchiveCannotWriteOutsideItsDirectory(t *testing.T) {
	var buf bytes.Buffer
	zip := gzip.NewWriter(&buf)
	out := tar.NewWriter(zip)
	_ = out.WriteHeader(&tar.Header{Name: "../escape.txt", Typeflag: tar.TypeReg, Mode: 0o644, Size: 1})
	_, _ = out.Write([]byte("x"))
	_ = out.Close()
	_ = zip.Close()
	dir := t.TempDir()
	if err := Unpack(&buf, dir); err == nil {
		t.Error("an archive that names a path outside the directory was unpacked")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escape.txt")); err == nil {
		t.Error("a file was written outside the directory")
	}
}

// entry is one thing to put in an archive made by hand.
type entry struct {
	header tar.Header
	body   string
}

// archiveOf builds an archive Pack would not: a test needs entries that are
// wrong on purpose.
func archiveOf(t *testing.T, entries ...entry) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	zip := gzip.NewWriter(&buf)
	out := tar.NewWriter(zip)
	for _, e := range entries {
		h := e.header
		h.Size = int64(len(e.body))
		if err := out.WriteHeader(&h); err != nil {
			t.Fatalf("WriteHeader(%q): %v", h.Name, err)
		}
		if _, err := out.Write([]byte(e.body)); err != nil {
			t.Fatalf("Write(%q): %v", h.Name, err)
		}
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zip.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf
}

func TestEveryNameOutsideTheDirectoryIsRefused(t *testing.T) {
	for _, name := range []string{"../escape.txt", "..", "/etc/escape.txt", "a/../../escape.txt", "a/b/../../../escape.txt", "./../escape.txt"} {
		for _, kind := range []byte{tar.TypeReg, tar.TypeDir, tar.TypeSymlink} {
			parent := t.TempDir()
			dir := filepath.Join(parent, "dir")
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			// The entry before it is unpacked, and nothing after it is.
			err := Unpack(archiveOf(t,
				entry{header: tar.Header{Name: "before.txt", Typeflag: tar.TypeReg, Mode: 0o644}, body: "x"},
				entry{header: tar.Header{Name: name, Typeflag: kind, Mode: 0o644, Linkname: "before.txt"}},
				entry{header: tar.Header{Name: "after.txt", Typeflag: tar.TypeReg, Mode: 0o644}, body: "x"},
			), dir)
			want := fmt.Sprintf("the archive holds %q, which is outside the directory", name)
			if err == nil || err.Error() != want {
				t.Errorf("Unpack with %q (type %c) = %v, want %q", name, kind, err, want)
			}
			if _, err := os.Stat(filepath.Join(dir, "before.txt")); err != nil {
				t.Errorf("%q (type %c): the entry before it is missing: %v", name, kind, err)
			}
			if _, err := os.Stat(filepath.Join(dir, "after.txt")); err == nil {
				t.Errorf("%q (type %c): unpacking went on after the refusal", name, kind)
			}
			if left, _ := os.ReadDir(parent); len(left) != 1 {
				t.Errorf("%q (type %c): something was written beside the directory: %v", name, kind, left)
			}
		}
	}
}

func TestUnpackKeepsWhatItShouldAndPassesOverTheRest(t *testing.T) {
	dir := t.TempDir()
	err := Unpack(archiveOf(t,
		entry{header: tar.Header{Name: "./", Typeflag: tar.TypeDir, Mode: 0o755}},
		entry{header: tar.Header{Name: "a/./b/../file.txt", Typeflag: tar.TypeReg, Mode: 0o644}, body: "hello"},
		entry{header: tar.Header{Name: "locked/", Typeflag: tar.TypeDir, Mode: 0o050}},
		entry{header: tar.Header{Name: "secret.txt", Typeflag: tar.TypeReg, Mode: 0o004}, body: "s"},
		entry{header: tar.Header{Name: "setuid.sh", Typeflag: tar.TypeReg, Mode: 0o4755}, body: "#!/bin/sh\n"},
		entry{header: tar.Header{Name: "deep/link", Typeflag: tar.TypeSymlink, Linkname: "../a/file.txt", Mode: 0o777}},
		// Pack makes none of these, and Unpack leaves them out.
		entry{header: tar.Header{Name: "hard", Typeflag: tar.TypeLink, Linkname: "secret.txt"}},
		entry{header: tar.Header{Name: "pipe", Typeflag: tar.TypeFifo, Mode: 0o644}},
		entry{header: tar.Header{Name: "device", Typeflag: tar.TypeChar, Mode: 0o644}},
		entry{header: tar.Header{Name: "last.txt", Typeflag: tar.TypeReg, Mode: 0o644}, body: "end"},
	), dir)
	if err != nil {
		t.Fatalf("Unpack: %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "a", "file.txt")); string(data) != "hello" {
		t.Errorf("a/file.txt = %q, want %q", data, "hello")
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "last.txt")); string(data) != "end" {
		t.Errorf("last.txt = %q, want %q", data, "end")
	}
	// Whatever the archive says, the owner can still read and change what was unpacked.
	for name, want := range map[string]os.FileMode{"locked": 0o750, "secret.txt": 0o604, "a": 0o755, "deep": 0o755} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		// The process's umask may take permissions away, and never adds any.
		if got := info.Mode().Perm(); got&0o700 != want&0o700 || got&^want != 0 {
			t.Errorf("%s has mode %o, want %o less the umask", name, got, want)
		}
	}
	if info, err := os.Stat(filepath.Join(dir, "setuid.sh")); err != nil || info.Mode()&os.ModeSetuid != 0 || info.Mode().Perm()&0o100 == 0 {
		t.Errorf("setuid.sh: mode %v, %v; want it executable and not setuid", info, err)
	}
	if target, _ := os.Readlink(filepath.Join(dir, "deep", "link")); target != "../a/file.txt" {
		t.Errorf("deep/link points at %q, want %q", target, "../a/file.txt")
	}
	for _, name := range []string{"hard", "pipe", "device"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			t.Errorf("%s was unpacked", name)
		}
	}
}

func TestUnpackNeverWritesOverWhatIsThere(t *testing.T) {
	twice := func(kind byte) *bytes.Buffer {
		return archiveOf(t,
			entry{header: tar.Header{Name: "name", Typeflag: tar.TypeReg, Mode: 0o644}, body: "first"},
			entry{header: tar.Header{Name: "name", Typeflag: kind, Mode: 0o644, Linkname: "elsewhere"}},
		)
	}
	for _, kind := range []byte{tar.TypeReg, tar.TypeSymlink, tar.TypeDir} {
		dir := t.TempDir()
		if err := Unpack(twice(kind), dir); err == nil {
			t.Errorf("a second entry (type %c) with a name already unpacked was accepted", kind)
		}
		if data, _ := os.ReadFile(filepath.Join(dir, "name")); string(data) != "first" {
			t.Errorf("type %c: the first file now holds %q", kind, data)
		}
	}
	// Nor is a file made into a directory for a later entry to sit in.
	for _, kind := range []byte{tar.TypeReg, tar.TypeSymlink} {
		dir := t.TempDir()
		err := Unpack(archiveOf(t,
			entry{header: tar.Header{Name: "name", Typeflag: tar.TypeReg, Mode: 0o644}, body: "first"},
			entry{header: tar.Header{Name: "name/child", Typeflag: kind, Mode: 0o644, Linkname: "elsewhere"}},
		), dir)
		if err == nil {
			t.Errorf("an entry (type %c) under a name that is a file was accepted", kind)
		}
		if data, _ := os.ReadFile(filepath.Join(dir, "name")); string(data) != "first" {
			t.Errorf("type %c: the file now holds %q", kind, data)
		}
	}
	// A file is not written over a link the archive made earlier.
	outside := t.TempDir()
	dir := t.TempDir()
	err := Unpack(archiveOf(t,
		entry{header: tar.Header{Name: "link", Typeflag: tar.TypeSymlink, Linkname: filepath.Join(outside, "escape.txt")}},
		entry{header: tar.Header{Name: "link", Typeflag: tar.TypeReg, Mode: 0o644}, body: "x"},
	), dir)
	if err == nil {
		t.Error("a file with the name of a link was accepted")
	}
	if _, err := os.Stat(filepath.Join(outside, "escape.txt")); err == nil {
		t.Error("a file was written over a link, to outside the directory")
	}
}

func TestAnArchiveThatCannotBeReadSaysSo(t *testing.T) {
	// Bytes that do not compress, so that half the archive ends inside the file.
	noise := make([]byte, 1<<18)
	rand.New(rand.NewSource(1)).Read(noise)
	whole := archiveOf(t, entry{header: tar.Header{Name: "file.txt", Typeflag: tar.TypeReg, Mode: 0o644}, body: string(noise)}).Bytes()
	var notTar bytes.Buffer
	zip := gzip.NewWriter(&notTar)
	_, _ = zip.Write(bytes.Repeat([]byte("not a tar archive "), 100))
	_ = zip.Close()
	for name, data := range map[string][]byte{
		"nothing at all":        nil,
		"not compressed":        []byte("plain text"),
		"compressed, not a tar": notTar.Bytes(),
	} {
		err := Unpack(bytes.NewReader(data), t.TempDir())
		if err == nil || !strings.HasPrefix(err.Error(), "the archive could not be read: ") {
			t.Errorf("%s: Unpack = %v, want it to say the archive could not be read", name, err)
		}
	}
	// Cut short inside a file's contents: the copy fails, and its error is passed on as it is.
	err := Unpack(bytes.NewReader(whole[:len(whole)/2]), t.TempDir())
	if !errors.Is(err, io.ErrUnexpectedEOF) || strings.HasPrefix(err.Error(), "the archive could not be read") {
		t.Errorf("an archive cut short inside a file: Unpack = %v, want the bare error of the read", err)
	}
	if err := Unpack(archiveOf(t), t.TempDir()); err != nil {
		t.Errorf("an archive with nothing in it: %v", err)
	}
}
