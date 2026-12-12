package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"social-network-api/internal/db"
	"social-network-api/internal/models"
	"social-network-api/internal/services"
	"social-network-api/internal/storage"
	"social-network-api/internal/testdb"

	"github.com/gin-gonic/gin"
)

func uploadRequest(t *testing.T, content []byte) *httptest.ResponseRecorder {
	t.Helper()

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", "photo.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/upload", NewPhotoController(nil, nil).UploadPhoto)

	req := httptest.NewRequest(http.MethodPost, "/upload", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	return w
}

func TestUploadPhotoRejectsNonImages(t *testing.T) {
	// The name says .png, but the content is a script
	w := uploadRequest(t, []byte("#!/bin/sh\necho not an image\n"))

	if w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415, got %d: %s", w.Code, w.Body.String())
	}
}

func TestUploadPhotoRejectsLargeFiles(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n")
	w := uploadRequest(t, append(png, make([]byte, maxPhotoSize)...))

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d: %s", w.Code, w.Body.String())
	}
}

// fakeStorage keeps the last photo it was given and answers with a URL.
type fakeStorage struct {
	saved []byte
}

func (f *fakeStorage) Save(ctx context.Context, photo io.Reader, name string) (storage.Stored, error) {
	saved, err := io.ReadAll(photo)
	f.saved = saved
	return storage.Stored{URL: "https://cdn.example.com/" + name}, err
}

func TestUploadedPhotoRedirectsToItsURL(t *testing.T) {
	if testing.Short() {
		t.Skip("needs PostgreSQL in Docker; run without -short")
	}
	dsn, stop, err := testdb.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)

	gormDB, err := db.ConnectDatabase(models.Config{ConnectionString: dsn})
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeStorage{}
	controller := NewPhotoController(services.NewPhotoService(gormDB), fake)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/upload", controller.UploadPhoto)
	r.GET("/photo/:id", controller.GetPhoto)

	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 100)...)
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, _ := writer.CreateFormFile("file", "photo.png")
	if _, err := part.Write(png); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/upload", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	var uploaded struct {
		Data uint `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &uploaded); w.Code != http.StatusOK || err != nil {
		t.Fatalf("upload answered %d: %s", w.Code, w.Body.String())
	}
	if !bytes.Equal(fake.saved, png) {
		t.Fatalf("the storage got %d bytes instead of the photo", len(fake.saved))
	}

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/photo/%d", uploaded.Data), nil))
	location := w.Header().Get("Location")
	if w.Code != http.StatusFound || !strings.HasPrefix(location, "https://cdn.example.com/") {
		t.Fatalf("expected a redirect to the storage, got %d to %q", w.Code, location)
	}
}
