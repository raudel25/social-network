// Package storage saves the photos people upload: in Cloudinary in
// production, on the local disk in development.
package storage

import (
	"context"
	"io"
	"os"
	"path/filepath"
)

// Stored is where a photo was saved: a URL to redirect to, or a local file
// to serve.
type Stored struct {
	URL      string
	Filename string
}

type Storage interface {
	// Save stores the photo under name, which must be unique
	Save(ctx context.Context, photo io.Reader, name string) (Stored, error)
}

// Local saves photos in a directory. The disk of a container is lost on every
// deploy, so it is only for development.
type Local struct {
	dir string
}

func NewLocal(dir string) (*Local, error) {
	if err := os.MkdirAll(dir, os.ModePerm); err != nil {
		return nil, err
	}

	return &Local{dir: dir}, nil
}

func (l *Local) Save(ctx context.Context, photo io.Reader, name string) (Stored, error) {
	path := filepath.Join(l.dir, name)

	file, err := os.Create(path)
	if err != nil {
		return Stored{}, err
	}

	if _, err := io.Copy(file, photo); err != nil {
		file.Close() //nolint:errcheck // the copy error is the one to report
		return Stored{}, err
	}

	return Stored{Filename: path}, file.Close()
}
