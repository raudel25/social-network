package storage

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The example of "Generating authentication signatures" in Cloudinary's
// documentation.
func TestSignatureMatchesCloudinaryDocs(t *testing.T) {
	c := &Cloudinary{apiSecret: "abcd"}

	signature := c.sign(map[string]string{
		"eager":     "w_400,h_300,c_pad|w_260,h_200,c_crop",
		"public_id": "sample_image",
		"timestamp": "1315060510",
	})

	if signature != "bfd09f95f331f558cbd1320e67aa8d488770583e" {
		t.Fatalf("unexpected signature %s", signature)
	}
}

func TestNewCloudinaryRejectsIncompleteURLs(t *testing.T) {
	for _, raw := range []string{"", "https://key:secret@cloud", "cloudinary://key@cloud", "cloudinary://key:secret@"} {
		if _, err := NewCloudinary(raw); err == nil {
			t.Errorf("%q should be rejected", raw)
		}
	}
}

func fakeCloudinary(t *testing.T, handler http.HandlerFunc) *Cloudinary {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	c, err := NewCloudinary("cloudinary://key:secret@demo")
	if err != nil {
		t.Fatal(err)
	}
	c.baseURL = server.URL
	c.now = func() time.Time { return time.Unix(1700000000, 0) }

	return c
}

func TestSaveSendsASignedUpload(t *testing.T) {
	c := fakeCloudinary(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1_1/demo/image/upload" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatal(err)
		}

		want := map[string]string{
			"api_key":   "key",
			"folder":    "social-network",
			"public_id": "photo-1",
			"timestamp": "1700000000",
			"signature": (&Cloudinary{apiSecret: "secret"}).sign(map[string]string{
				"folder": "social-network", "public_id": "photo-1", "timestamp": "1700000000",
			}),
		}
		for key, value := range want {
			if got := r.FormValue(key); got != value {
				t.Errorf("%s: expected %q, got %q", key, value, got)
			}
		}

		file, _, err := r.FormFile("file")
		if err != nil {
			t.Fatal(err)
		}
		content, _ := io.ReadAll(file)
		if string(content) != "image bytes" {
			t.Errorf("unexpected file %q", content)
		}

		json.NewEncoder(w).Encode(map[string]string{ //nolint:errcheck // test server
			"secure_url": "https://res.cloudinary.com/demo/image/upload/social-network/photo-1.png",
		})
	})

	stored, err := c.Save(context.Background(), strings.NewReader("image bytes"), "photo-1")
	if err != nil {
		t.Fatal(err)
	}
	if stored.URL != "https://res.cloudinary.com/demo/image/upload/social-network/photo-1.png" || stored.Filename != "" {
		t.Fatalf("unexpected result %+v", stored)
	}
}

func TestSaveReportsCloudinaryErrors(t *testing.T) {
	c := fakeCloudinary(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error": {"message": "Invalid Signature"}}`)) //nolint:errcheck // test server
	})

	_, err := c.Save(context.Background(), strings.NewReader("image bytes"), "photo-1")
	if err == nil || !strings.Contains(err.Error(), "Invalid Signature") {
		t.Fatalf("expected the error of cloudinary, got %v", err)
	}
}
