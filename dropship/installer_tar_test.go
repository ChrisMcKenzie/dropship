package dropship

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"io/ioutil"
	"os"
	"path/filepath"
	"testing"
)

func TestTarInstall(t *testing.T) {
	buf, err := CreateTar()
	if err != nil {
		t.Error(err)
	}

	var badGzip bytes.Buffer
	badGzip.Write([]byte("hello"))

	var badTar bytes.Buffer
	gw := gzip.NewWriter(&badTar)
	gw.Write([]byte("hello"))
	defer gw.Close()

	cases := []struct {
		tarball io.Reader
		count   int
		err     error
	}{
		{&buf, 3, nil},
		{nil, 0, ErrNilReader},
		{&badGzip, 0, io.ErrUnexpectedEOF},
		{&badTar, 0, io.ErrUnexpectedEOF},
	}

	var tarInstaller TarInstaller
	for _, test := range cases {
		count, err := tarInstaller.Install("/tmp/", test.tarball)
		if err != test.err {
			t.Errorf("Install: Expected error to equal %v got: %v", test.err, err)
		}

		if count != test.count {
			t.Errorf("Install: Expected %d files to be installed got %v", test.count, count)
		}
	}
}

func CreateTar() (buf bytes.Buffer, err error) {
	// Create a new tar archive.
	gw := gzip.NewWriter(&buf)
	defer gw.Close()
	tw := tar.NewWriter(gw)
	defer tw.Close()

	// Add some files to the archive.
	var files = []struct {
		Name, Body string
	}{
		{"readme.txt", "This archive contains some text files."},
		{"gopher.txt", "Gopher names:\nGeorge\nGeoffrey\nGonzo"},
		{"todo.txt", "Get animal handling licence."},
	}
	for _, file := range files {
		hdr := &tar.Header{
			Name: file.Name,
			Mode: 0600,
			Size: int64(len(file.Body)),
		}
		if err = tw.WriteHeader(hdr); err != nil {
			return
		}
		if _, err = tw.Write([]byte(file.Body)); err != nil {
			return
		}
	}

	return
}

type tarFile struct {
	Name string
	Body string
}

func createTarWithFiles(files []tarFile) (buf bytes.Buffer, err error) {
	gw := gzip.NewWriter(&buf)
	defer gw.Close()

	tw := tar.NewWriter(gw)
	defer tw.Close()

	for _, file := range files {
		hdr := &tar.Header{
			Name: file.Name,
			Mode: 0600,
			Size: int64(len(file.Body)),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return buf, err
		}
		if _, err := tw.Write([]byte(file.Body)); err != nil {
			return buf, err
		}
	}

	return
}

func TestTarInstallRejectsPathTraversal(t *testing.T) {
	root, err := ioutil.TempDir("", "dropship-tar-traversal-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)

	dest := filepath.Join(root, "dest", "current")
	if err := os.MkdirAll(dest, 0755); err != nil {
		t.Fatal(err)
	}
	outsidePath := filepath.Join(root, "evil.txt")

	buf, err := createTarWithFiles([]tarFile{{Name: "../../evil.txt", Body: "evil"}})
	if err != nil {
		t.Fatal(err)
	}

	var installer TarInstaller
	count, err := installer.Install(dest, bytes.NewReader(buf.Bytes()))
	if err == nil {
		t.Fatal("Install: expected path traversal error, got nil")
	}
	if count != 0 {
		t.Errorf("Install: expected 0 files installed, got %d", count)
	}
	if _, err := os.Stat(outsidePath); !os.IsNotExist(err) {
		t.Fatalf("Install: expected %q not to exist, stat error: %v", outsidePath, err)
	}
}

func TestWritePathRejectsPathTraversal(t *testing.T) {
	root, err := ioutil.TempDir("", "dropship-writepath-traversal-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)

	dest := filepath.Join(root, "dest", "current")
	if err := os.MkdirAll(dest, 0755); err != nil {
		t.Fatal(err)
	}
	outsidePath := filepath.Join(root, "evil.txt")

	buf, err := createTarWithFiles([]tarFile{{Name: "../../evil.txt", Body: "evil"}})
	if err != nil {
		t.Fatal(err)
	}

	gr, err := gzip.NewReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer gr.Close()

	tr := tar.NewReader(gr)
	hdr, err := tr.Next()
	if err != nil {
		t.Fatal(err)
	}

	if err := writePath(hdr, tr, dest); err == nil {
		t.Fatal("writePath: expected path traversal error, got nil")
	}
	if _, err := os.Stat(outsidePath); !os.IsNotExist(err) {
		t.Fatalf("writePath: expected %q not to exist, stat error: %v", outsidePath, err)
	}
}

func TestTarInstallWritesNestedPath(t *testing.T) {
	root, err := ioutil.TempDir("", "dropship-tar-nested-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)

	dest := filepath.Join(root, "dest")

	buf, err := createTarWithFiles([]tarFile{{Name: "nested/file.txt", Body: "nested"}})
	if err != nil {
		t.Fatal(err)
	}

	var installer TarInstaller
	count, err := installer.Install(dest, bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("Install: unexpected error: %v", err)
	}
	if count != 1 {
		t.Errorf("Install: expected 1 file installed, got %d", count)
	}

	body, err := ioutil.ReadFile(filepath.Join(dest, "nested", "file.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "nested" {
		t.Errorf("Install: expected nested file content %q, got %q", "nested", body)
	}
}
