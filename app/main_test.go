/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/
package app

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type testRole struct {
	ID          uint64 `json:"id" otmc:"primary;auto"`
	Name        string `json:"name" otmc:"required;unique"`
	Description string `json:"description"`
}

type testUser struct {
	ID        uint64    `json:"id" otmc:"primary;auto"`
	Name      string    `json:"name" otmc:"required"`
	Email     string    `json:"email" otmc:"required;unique"`
	Password  string    `json:"-"` // json:"-" -> not part of the API schema
	RoleID    uint64    `json:"role_id"`
	Role      *testRole `json:"role,omitempty"`
	CreatedAt string    `json:"created_at"`
}

func newTestApp(t *testing.T) *App {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), "test.db")
	app := New(Config{
		Name:     "Test App",
		Database: DatabaseConfig{Driver: "sqlite", DSN: dsn},
	})
	app.Register(&testRole{}, &testUser{})
	if err := app.Initializer(); err != nil {
		t.Fatalf("Initializer: %v", err)
	}
	t.Cleanup(func() { app.Store().Close() })
	return app
}

func do(t *testing.T, app *App, method, path, body string) (*http.Response, []byte) {
	t.Helper()
	var rdr io.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, rdr)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := app.Fiber().Test(req, -1)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, b
}

func TestCRUDLifecycle(t *testing.T) {
	app := newTestApp(t)

	// health
	resp, b := do(t, app, "GET", "/healthz", "")
	if resp.StatusCode != 200 || !strings.Contains(string(b), `"ok"`) {
		t.Fatalf("healthz: %d %s", resp.StatusCode, b)
	}

	// create role
	resp, b = do(t, app, "POST", "/api/test_role", `{"name":"admin","description":"Administrators"}`)
	if resp.StatusCode != 201 {
		t.Fatalf("create role: %d %s", resp.StatusCode, b)
	}
	if !strings.Contains(string(b), `"id":1`) {
		t.Fatalf("create role body: %s", b)
	}

	// unique violation -> 409
	resp, b = do(t, app, "POST", "/api/test_role", `{"name":"admin"}`)
	if resp.StatusCode != 409 {
		t.Fatalf("unique role: %d %s", resp.StatusCode, b)
	}

	// missing required -> 422
	resp, b = do(t, app, "POST", "/api/test_role", `{"description":"no name"}`)
	if resp.StatusCode != 422 {
		t.Fatalf("required role: %d %s", resp.StatusCode, b)
	}

	// create user
	resp, b = do(t, app, "POST", "/api/test_user", `{"name":"Alice","email":"a@x.com","role_id":1}`)
	if resp.StatusCode != 201 {
		t.Fatalf("create user: %d %s", resp.StatusCode, b)
	}

	// duplicate email -> 409
	resp, b = do(t, app, "POST", "/api/test_user", `{"name":"Bob","email":"a@x.com"}`)
	if resp.StatusCode != 409 {
		t.Fatalf("unique email: %d %s", resp.StatusCode, b)
	}

	// list
	resp, b = do(t, app, "GET", "/api/test_user", "")
	if resp.StatusCode != 200 || !strings.Contains(string(b), `"total":1`) {
		t.Fatalf("list users: %d %s", resp.StatusCode, b)
	}
	if strings.Contains(string(b), "password") {
		t.Fatalf("hidden field leaked: %s", b)
	}

	// filter by field
	resp, b = do(t, app, "GET", "/api/test_user?email=a@x.com", "")
	if resp.StatusCode != 200 || !strings.Contains(string(b), `"total":1`) {
		t.Fatalf("filter users: %d %s", resp.StatusCode, b)
	}
	resp, b = do(t, app, "GET", "/api/test_user?email=none@x.com", "")
	if !strings.Contains(string(b), `"total":0`) {
		t.Fatalf("filter miss: %s", b)
	}

	// search
	resp, b = do(t, app, "GET", "/api/test_user/search?keyword=alice", "")
	if resp.StatusCode != 200 || !strings.Contains(string(b), `"total":1`) {
		t.Fatalf("search users: %d %s", resp.StatusCode, b)
	}

	// get
	resp, b = do(t, app, "GET", "/api/test_user/1", "")
	if resp.StatusCode != 200 || !strings.Contains(string(b), `"Alice"`) {
		t.Fatalf("get user: %d %s", resp.StatusCode, b)
	}

	// patch
	resp, b = do(t, app, "PATCH", "/api/test_user/1", `{"name":"Alicia"}`)
	if resp.StatusCode != 200 || !strings.Contains(string(b), `"Alicia"`) {
		t.Fatalf("patch user: %d %s", resp.StatusCode, b)
	}

	// put (full update)
	resp, b = do(t, app, "PUT", "/api/test_user/1", `{"name":"Alice","email":"a@x.com","role_id":1}`)
	if resp.StatusCode != 200 {
		t.Fatalf("put user: %d %s", resp.StatusCode, b)
	}

	resp, b = do(t, app, "POST", "/api/test_user", `{"name":"Carol","email":"c@x.com"}`)
	if resp.StatusCode != 201 {
		t.Fatalf("create user2: %d %s", resp.StatusCode, b)
	}

	// update many
	resp, b = do(t, app, "PATCH", "/api/test_user?ids=1,2", `{"name":"Bulk"}`)
	if resp.StatusCode != 200 || !strings.Contains(string(b), `"updated":2`) {
		t.Fatalf("update many: %d %s", resp.StatusCode, b)
	}
	resp, b = do(t, app, "GET", "/api/test_user/2", "")
	if resp.StatusCode != 200 || !strings.Contains(string(b), `"Bulk"`) {
		t.Fatalf("get patched user2: %d %s", resp.StatusCode, b)
	}

	// missing ids -> 400
	resp, b = do(t, app, "PATCH", "/api/test_user", `{"name":"X"}`)
	if resp.StatusCode != 400 {
		t.Fatalf("update many without ids: %d %s", resp.StatusCode, b)
	}

	// delete many
	resp, b = do(t, app, "DELETE", "/api/test_user?ids=2", "")
	if resp.StatusCode != 200 || !strings.Contains(string(b), `"deleted":1`) {
		t.Fatalf("delete many: %d %s", resp.StatusCode, b)
	}

	// delete
	resp, b = do(t, app, "DELETE", "/api/test_user/1", "")
	if resp.StatusCode != 200 {
		t.Fatalf("delete user: %d %s", resp.StatusCode, b)
	}
	resp, b = do(t, app, "GET", "/api/test_user/1", "")
	if resp.StatusCode != 404 {
		t.Fatalf("get deleted: %d %s", resp.StatusCode, b)
	}
}

func TestUploadFile(t *testing.T) {
	// Not t.TempDir: Fiber's SendFile keeps a ~10s fasthttp.FS cache that
	// locks files on Windows, so immediate removal would fail.
	uploadDir, err := os.MkdirTemp("", "otmc-upload-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for i := 0; i < 30; i++ {
			if os.RemoveAll(uploadDir) == nil {
				return
			}
			time.Sleep(500 * time.Millisecond)
		}
	})
	app := New(Config{
		Name:      "Upload App",
		UploadDir: uploadDir,
		Database:  DatabaseConfig{Driver: "sqlite", DSN: filepath.Join(t.TempDir(), "test.db")},
	})
	if err := app.Initializer(); err != nil {
		t.Fatalf("Initializer: %v", err)
	}
	t.Cleanup(func() { app.Store().Close() })

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	fw, err := w.CreateFormFile("file", "hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write([]byte("hello world")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest("POST", "/api/file/upload", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp, err := app.Fiber().Test(req, -1)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 201 {
		t.Fatalf("upload status: %d %s", resp.StatusCode, b)
	}

	got, err := os.ReadFile(filepath.Join(uploadDir, "hello.txt"))
	if err != nil {
		t.Fatalf("read uploaded file: %v", err)
	}
	if string(got) != "hello world" {
		t.Fatalf("uploaded content: %q", got)
	}

	// dir traversal is rejected
	var body2 bytes.Buffer
	w2 := multipart.NewWriter(&body2)
	fw2, _ := w2.CreateFormFile("file", "x.txt")
	fw2.Write([]byte("x"))
	w2.Close()
	req2 := httptest.NewRequest("POST", "/api/file/upload?dir=../../etc", &body2)
	req2.Header.Set("Content-Type", w2.FormDataContentType())
	resp2, err := app.Fiber().Test(req2, -1)
	if err != nil {
		t.Fatalf("upload2: %v", err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != 400 {
		t.Fatalf("traversal status: %d", resp2.StatusCode)
	}

	// upload into a resolved subdirectory: POST /file/upload/:id
	var body3 bytes.Buffer
	w3 := multipart.NewWriter(&body3)
	fw3, _ := w3.CreateFormFile("file", "nested.txt")
	fw3.Write([]byte("nested content"))
	w3.Close()
	req3u := httptest.NewRequest("POST", "/api/file/upload/sub", &body3)
	req3u.Header.Set("Content-Type", w3.FormDataContentType())
	resp3u, err := app.Fiber().Test(req3u, -1)
	if err != nil {
		t.Fatalf("upload :id: %v", err)
	}
	resp3u.Body.Close()
	if resp3u.StatusCode != 201 {
		t.Fatalf("upload :id status: %d", resp3u.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(uploadDir, "sub", "nested.txt")); err != nil {
		t.Fatalf("uploaded file not found under resolved dir: %v", err)
	}

	// built-in file routes resolve :id as a file name under UploadDir
	resp3, err := app.Fiber().Test(httptest.NewRequest("GET", "/api/file/read/hello.txt", nil), -1)
	if err != nil {
		t.Fatalf("read content: %v", err)
	}
	b3, _ := io.ReadAll(resp3.Body)
	resp3.Body.Close()
	if resp3.StatusCode != 200 || !strings.Contains(string(b3), "hello world") {
		t.Fatalf("read content: %d %s", resp3.StatusCode, b3)
	}

	putReq := httptest.NewRequest("PUT", "/api/file/update/hello.txt",
		strings.NewReader(`{"content":"updated content"}`))
	putReq.Header.Set("Content-Type", "application/json")
	resp4, err := app.Fiber().Test(putReq, -1)
	if err != nil {
		t.Fatalf("update content: %v", err)
	}
	resp4.Body.Close()
	if resp4.StatusCode != 200 {
		t.Fatalf("update content status: %d", resp4.StatusCode)
	}

	resp5, err := app.Fiber().Test(httptest.NewRequest("GET", "/api/file/download/hello.txt", nil), -1)
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	b5, _ := io.ReadAll(resp5.Body)
	resp5.Body.Close()
	if resp5.StatusCode != 200 || string(b5) != "updated content" {
		t.Fatalf("download: %d %q", resp5.StatusCode, b5)
	}
	if cd := resp5.Header.Get("Content-Disposition"); !strings.Contains(cd, "attachment") {
		t.Fatalf("download disposition: %q", cd)
	}

	resp6, err := app.Fiber().Test(httptest.NewRequest("GET", "/api/file/preview/hello.txt", nil), -1)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	b6, _ := io.ReadAll(resp6.Body)
	resp6.Body.Close()
	if resp6.StatusCode != 200 || string(b6) != "updated content" {
		t.Fatalf("preview: %d %q", resp6.StatusCode, b6)
	}
	if cd := resp6.Header.Get("Content-Disposition"); !strings.Contains(cd, "inline") {
		t.Fatalf("preview disposition: %q", cd)
	}

	// missing file -> 404, invalid id -> 400
	resp7, err := app.Fiber().Test(httptest.NewRequest("GET", "/api/file/download/missing.txt", nil), -1)
	if err != nil {
		t.Fatalf("download missing: %v", err)
	}
	resp7.Body.Close()
	if resp7.StatusCode != 404 {
		t.Fatalf("missing file status: %d", resp7.StatusCode)
	}
	resp8, err := app.Fiber().Test(httptest.NewRequest("GET", "/api/file/download/..", nil), -1)
	if err != nil {
		t.Fatalf("download invalid: %v", err)
	}
	resp8.Body.Close()
	if resp8.StatusCode != 400 {
		t.Fatalf("invalid id status: %d", resp8.StatusCode)
	}
}

type testAccount struct {
	ID       uint64 `json:"id" otmc:"primary;auto"`
	Username string `json:"username" otmc:"required;unique"`
	Password string `json:"password,omitempty" otmc:"hidden;hash=bcrypt"`
}

func storedPassword(t *testing.T, app *App, id uint64) string {
	t.Helper()
	var row struct {
		Password string
	}
	if err := app.Store().GormDB().Table("test_account").
		Where("id = ?", id).Take(&row).Error; err != nil {
		t.Fatalf("read stored password: %v", err)
	}
	return row.Password
}

func TestPasswordHashing(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "hash.db")
	app := New(Config{
		Name:     "Hash App",
		Database: DatabaseConfig{Driver: "sqlite", DSN: dsn},
	})
	app.Register(&testAccount{})
	if err := app.Initializer(); err != nil {
		t.Fatalf("Initializer: %v", err)
	}
	t.Cleanup(func() { app.Store().Close() })

	// create -> plaintext is bcrypt-hashed before insert
	resp, b := do(t, app, "POST", "/api/test_account", `{"username":"u1","password":"secret"}`)
	if resp.StatusCode != 201 {
		t.Fatalf("create account: %d %s", resp.StatusCode, b)
	}
	hash := storedPassword(t, app, 1)
	if !strings.HasPrefix(hash, "$2") {
		t.Fatalf("password not hashed: %q", hash)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte("secret")); err != nil {
		t.Fatalf("hash does not match plaintext: %v", err)
	}
	if strings.Contains(string(b), "secret") || strings.Contains(string(b), "$2") {
		t.Fatalf("password leaked in response: %s", b)
	}

	// patch without password -> stored hash untouched
	resp, b = do(t, app, "PATCH", "/api/test_account/1", `{"username":"u2"}`)
	if resp.StatusCode != 200 {
		t.Fatalf("patch username: %d %s", resp.StatusCode, b)
	}
	if got := storedPassword(t, app, 1); got != hash {
		t.Fatalf("password changed on unrelated patch: %q -> %q", hash, got)
	}

	// patch with new plaintext -> re-hashed, old hash no longer matches
	resp, b = do(t, app, "PATCH", "/api/test_account/1", `{"password":"newsecret"}`)
	if resp.StatusCode != 200 {
		t.Fatalf("patch password: %d %s", resp.StatusCode, b)
	}
	newHash := storedPassword(t, app, 1)
	if newHash == hash {
		t.Fatal("password was not re-hashed")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(newHash), []byte("newsecret")); err != nil {
		t.Fatalf("new hash does not match: %v", err)
	}

	// resending the stored hash is not double-hashed
	resp, b = do(t, app, "PATCH", "/api/test_account/1", `{"password":"`+newHash+`"}`)
	if resp.StatusCode != 200 {
		t.Fatalf("patch hash: %d %s", resp.StatusCode, b)
	}
	if got := storedPassword(t, app, 1); got != newHash {
		t.Fatal("stored hash was re-hashed")
	}
}
