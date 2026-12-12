package config

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strings"
	"testing"

	"social-network-api/internal/db"
	"social-network-api/internal/docs"
	"social-network-api/internal/models"
	"social-network-api/internal/storage"
	"social-network-api/internal/testdb"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/gin-gonic/gin"
)

func loadSpec(t *testing.T) *openapi3.T {
	t.Helper()

	loader := openapi3.NewLoader()
	spec, err := loader.LoadFromData(docs.Spec)
	if err != nil {
		t.Fatal(err)
	}
	if err := spec.Validate(loader.Context); err != nil {
		t.Fatalf("openapi.yaml is not a valid OpenAPI description: %v", err)
	}

	return spec
}

// specOperations returns every operation of the spec, as "GET /post/{id}".
func specOperations(spec *openapi3.T) map[string]bool {
	operations := map[string]bool{}
	for path, item := range spec.Paths.Map() {
		for method := range item.Operations() {
			operations[method+" "+path] = true
		}
	}

	return operations
}

var ginParam = regexp.MustCompile(`:(\w+)`)

// TestEveryRouteIsDocumented fails when a route is added without describing
// it in openapi.yaml, or the description keeps a route that is gone.
func TestEveryRouteIsDocumented(t *testing.T) {
	gin.SetMode(gin.TestMode)
	operations := specOperations(loadSpec(t))

	routes := map[string]bool{}
	for _, route := range NewRouter(models.Config{SecretKey: "secret"}, nil, nil).Routes() {
		if route.Path == "/docs" || route.Path == "/openapi.yaml" {
			continue
		}
		routes[route.Method+" "+ginParam.ReplaceAllString(route.Path, "{$1}")] = true
	}

	for route := range routes {
		if !operations[route] {
			t.Errorf("%s is not in openapi.yaml", route)
		}
	}
	for operation := range operations {
		if !routes[operation] {
			t.Errorf("%s is in openapi.yaml but not in the router", operation)
		}
	}
}

func TestDocsAreServed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := NewRouter(models.Config{SecretKey: "secret"}, nil, nil)

	for path, want := range map[string]string{"/docs": "swagger-ui", "/openapi.yaml": "openapi: 3.0.3"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s: got %d", path, w.Code)
		}
	}
}

// contract sends requests to the API and checks each response against
// openapi.yaml, and each request that should succeed too.
type contract struct {
	t       *testing.T
	api     *gin.Engine
	spec    routers.Router
	covered map[string]bool
}

type call struct {
	method, path, token string
	json                any
	multipart           []byte // the file of an upload
	want                int
	binaryResponse      bool // an image, which the validator cannot decode
}

func (c *contract) do(request call) *httptest.ResponseRecorder {
	c.t.Helper()

	var body []byte
	contentType := ""
	switch {
	case request.json != nil:
		body, _ = json.Marshal(request.json)
		contentType = "application/json"
	case request.multipart != nil:
		buffer := &bytes.Buffer{}
		writer := multipart.NewWriter(buffer)
		part, _ := writer.CreateFormFile("file", "photo")
		_, _ = part.Write(request.multipart)
		_ = writer.Close()
		body = buffer.Bytes()
		contentType = writer.FormDataContentType()
	}

	newRequest := func() *http.Request {
		r := httptest.NewRequest(request.method, request.path, bytes.NewReader(body))
		if contentType != "" {
			r.Header.Set("Content-Type", contentType)
		}
		if request.token != "" {
			r.Header.Set("Authorization", "Bearer "+request.token)
		}
		return r
	}

	w := httptest.NewRecorder()
	c.api.ServeHTTP(w, newRequest())
	name := request.method + " " + request.path
	if w.Code != request.want {
		c.t.Fatalf("%s: expected %d, got %d: %s", name, request.want, w.Code, w.Body.String())
	}

	httpRequest := newRequest()
	route, pathParams, err := c.spec.FindRoute(httpRequest)
	if err != nil {
		c.t.Fatalf("%s is not in openapi.yaml: %v", name, err)
	}
	c.covered[route.Method+" "+route.Path] = true

	input := &openapi3filter.RequestValidationInput{
		Request:    httpRequest,
		PathParams: pathParams,
		Route:      route,
		Options:    &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc},
	}
	// A request that must fail may break the spec on purpose (a limit of 500)
	if request.want < 400 {
		if err := openapi3filter.ValidateRequest(context.Background(), input); err != nil {
			c.t.Fatalf("%s: the request does not match openapi.yaml: %v", name, err)
		}
	}

	err = openapi3filter.ValidateResponse(context.Background(), &openapi3filter.ResponseValidationInput{
		RequestValidationInput: input,
		Status:                 w.Code,
		Header:                 w.Header(),
		Body:                   io.NopCloser(bytes.NewReader(w.Body.Bytes())),
		Options:                &openapi3filter.Options{IncludeResponseStatus: true, ExcludeResponseBody: request.binaryResponse},
	})
	if err != nil {
		c.t.Fatalf("%s: the response does not match openapi.yaml: %v\n%s", name, err, w.Body.String())
	}

	return w
}

func data[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()

	var response struct{ Data T }
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}

	return response.Data
}

var png = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00")

// TestResponsesMatchTheSpec runs every operation of the API against a real
// database and checks that requests and responses are the ones openapi.yaml
// describes, so the description cannot fall behind the code.
func TestResponsesMatchTheSpec(t *testing.T) {
	if testing.Short() {
		t.Skip("needs PostgreSQL in Docker; run without -short")
	}
	gin.SetMode(gin.TestMode)

	dsn, stop, err := testdb.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	database, err := db.ConnectDatabase(models.Config{ConnectionString: dsn})
	if err != nil {
		t.Fatal(err)
	}
	photos, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	spec := loadSpec(t)
	specRouter, err := gorillamux.NewRouter(spec)
	if err != nil {
		t.Fatal(err)
	}
	c := &contract{t: t, api: NewRouter(models.Config{SecretKey: "secret"}, database, photos), spec: specRouter, covered: map[string]bool{}}

	type login struct {
		Token   string
		Profile struct{ ID uint }
	}
	register := func(username string) login {
		w := c.do(call{method: "POST", path: "/auth/register", want: 200, json: map[string]string{
			"name": "Name of " + username, "username": username, "email": username + "@example.com", "password": "password123"}})
		return data[login](t, w)
	}

	// Auth
	ada := register("ada")
	bob := register("bob")
	c.do(call{method: "POST", path: "/auth/register", want: 409, json: map[string]string{
		"name": "Ada", "username": "ada", "email": "other@example.com", "password": "password123"}})
	c.do(call{method: "POST", path: "/auth/register", want: 400, json: map[string]string{
		"name": "Eve", "username": "eve", "email": "eve@example.com", "password": "short"}})
	c.do(call{method: "POST", path: "/auth/login", want: 200, json: map[string]string{"username": "ada@example.com", "password": "password123"}})
	c.do(call{method: "POST", path: "/auth/login", want: 401, json: map[string]string{"username": "ada", "password": "wrong-password"}})
	c.do(call{method: "POST", path: "/auth/renew", want: 200, token: ada.Token})
	c.do(call{method: "POST", path: "/auth/renew", want: 401, token: "not-a-token"})

	// Photos
	photoID := data[uint](t, c.do(call{method: "POST", path: "/photo/upload", want: 200, token: ada.Token, multipart: png}))
	c.do(call{method: "POST", path: "/photo/upload", want: 415, token: ada.Token, multipart: []byte("just text")})
	c.do(call{method: "GET", path: fmt.Sprintf("/photo/%d", photoID), want: 200, binaryResponse: true})
	c.do(call{method: "GET", path: "/photo/999", want: 404})

	// Posts, follows, reposts, comments and reactions
	text := map[string]string{"text": "Hello", "html": "<p>Hello</p>"}
	c.do(call{method: "POST", path: "/post", want: 200, token: ada.Token, json: map[string]any{"richText": text, "photoId": photoID}})
	c.do(call{method: "POST", path: "/post", want: 404, token: ada.Token, json: map[string]any{"richText": text, "photoId": 999}})
	c.do(call{method: "POST", path: fmt.Sprintf("/profile/followUnFollow/%d", ada.Profile.ID), want: 200, token: bob.Token})
	c.do(call{method: "POST", path: fmt.Sprintf("/profile/followUnFollow/%d", bob.Profile.ID), want: 400, token: bob.Token})

	type post struct{ ID uint }
	adaPosts := data[struct{ Rows []post }](t, c.do(call{method: "GET", path: "/post/user/ada?page=1&limit=10", want: 200, token: bob.Token}))
	original := adaPosts.Rows[0].ID
	c.do(call{method: "POST", path: "/post", want: 200, token: bob.Token, json: map[string]any{"richText": text, "rePostId": original}})
	c.do(call{method: "POST", path: fmt.Sprintf("/post/message/%d", original), want: 200, token: bob.Token, json: map[string]any{"richText": text}})
	c.do(call{method: "POST", path: "/post/message/999", want: 404, token: bob.Token, json: map[string]any{"richText": text}})
	c.do(call{method: "POST", path: fmt.Sprintf("/post/reaction/%d", original), want: 200, token: bob.Token})
	c.do(call{method: "POST", path: "/post/reaction/abc", want: 400, token: bob.Token})

	// The feed, two pages
	first := data[struct{ NextCursor *uint }](t, c.do(call{method: "GET", path: "/post?limit=1", want: 200, token: bob.Token}))
	if first.NextCursor == nil {
		t.Fatal("expected a second page of the feed")
	}
	c.do(call{method: "GET", path: fmt.Sprintf("/post?limit=1&cursor=%d", *first.NextCursor), want: 200, token: bob.Token})
	c.do(call{method: "GET", path: "/post?limit=500", want: 400, token: bob.Token})
	c.do(call{method: "GET", path: "/post", want: 401})

	bobPosts := data[struct{ Rows []post }](t, c.do(call{method: "GET", path: "/post/user/bob?page=1&limit=10", want: 200, token: ada.Token}))
	c.do(call{method: "GET", path: fmt.Sprintf("/post/%d", bobPosts.Rows[0].ID), want: 200, token: ada.Token})
	c.do(call{method: "GET", path: fmt.Sprintf("/post/%d", original), want: 200, token: ada.Token})
	c.do(call{method: "GET", path: "/post/999", want: 404, token: ada.Token})
	c.do(call{method: "GET", path: "/post/user/nobody?page=1&limit=10", want: 404, token: ada.Token})
	c.do(call{method: "GET", path: fmt.Sprintf("/post/rePost/%d?page=1&limit=10", original), want: 200, token: ada.Token})

	// Profiles
	c.do(call{method: "PUT", path: "/profile", want: 200, token: ada.Token, json: map[string]any{"name": "Ada L.", "profilePhotoId": photoID, "richText": text}})
	c.do(call{method: "PUT", path: "/profile", want: 404, token: ada.Token, json: map[string]any{"name": "Ada L.", "bannerPhotoId": 999}})
	c.do(call{method: "GET", path: "/profile?page=1&limit=10", want: 200, token: ada.Token})
	c.do(call{method: "GET", path: "/profile/search?search=ada&page=1&limit=10", want: 200, token: bob.Token})
	c.do(call{method: "GET", path: "/profile/search?search=ada", want: 400, token: bob.Token})
	c.do(call{method: "GET", path: "/profile/user/ada", want: 200, token: bob.Token})
	c.do(call{method: "GET", path: "/profile/user/nobody", want: 404, token: bob.Token})
	c.do(call{method: "GET", path: "/profile/followed/ada?page=1&limit=10", want: 200, token: bob.Token})
	c.do(call{method: "GET", path: "/profile/follower/bob?page=1&limit=10", want: 200, token: bob.Token})
	c.do(call{method: "GET", path: fmt.Sprintf("/profile/reactions/%d?page=1&limit=10", original), want: 200, token: ada.Token})

	var missing []string
	for operation := range specOperations(spec) {
		if !c.covered[operation] {
			missing = append(missing, operation)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("operations of openapi.yaml without a call in this test: %v", missing)
	}
}
