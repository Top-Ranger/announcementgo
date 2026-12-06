package main

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Top-Ranger/announcementgo/auth"
	"github.com/Top-Ranger/announcementgo/registry"
	"github.com/Top-Ranger/announcementgo/server"
)

type fakePlugin struct {
	changed *int32
}

func (f *fakePlugin) GetConfig() template.HTML { return "" }

func (f *fakePlugin) ProcessConfigChange(r *http.Request) error {
	atomic.AddInt32(f.changed, 1)
	return nil
}

func (f *fakePlugin) NewAnnouncement(a registry.Announcement, id string) {}

func TestSmoke(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	dir := t.TempDir()
	ds, ok := registry.GetDataSafe("file")
	if !ok {
		t.Fatal("no file datasafe")
	}
	if err := ds.InitialiseDatasafe([]byte(filepath.Join(dir, "data"))); err != nil {
		t.Fatal(err)
	}
	registry.CurrentDataSafe = ds
	if err := auth.Initialise(); err != nil {
		t.Fatal(err)
	}
	server.ConfigCookieSecure(true)
	if err := server.InitialiseServer(server.Config{Address: "localhost:0", PathDSGVO: filepath.Join(wd, "DSGVO.md"), PathImpressum: filepath.Join(wd, "impressum.md"), CookieTimeMinute: 60}); err != nil {
		t.Fatal(err)
	}
	cfgDir := filepath.Join(dir, "cfg")
	os.MkdirAll(cfgDir, 0o755)
	changed := new(int32)
	err = registry.RegisterPlugin(func(key, shortDescription string, errorChannel chan string) (registry.Plugin, error) {
		return &fakePlugin{changed: changed}, nil
	}, "fake")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(cfgDir, "test.json"), []byte(`{"Key":"test","ShortDescription":"t","Plugins":["fake"],"UsersSeeErrors":true,"UsersCanDeleteMessages":true,"PasswordMethod":"plain","PasswordAdmin":["admin"],"PasswordUser":["test"]}`), 0o644)
	if err := LoadAnnouncements(cfgDir); err != nil {
		t.Fatal(err)
	}
	maxAnnouncementBytes = defaultMaxAnnouncementBytes

	do := func(method, path, body, cookie string) *httptest.ResponseRecorder {
		var r *http.Request
		if body != "" {
			r = httptest.NewRequest(method, path, strings.NewReader(body))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		} else {
			r = httptest.NewRequest(method, path, nil)
		}
		if cookie != "" {
			r.Header.Set("Cookie", cookie)
		}
		rw := httptest.NewRecorder()
		http.DefaultServeMux.ServeHTTP(rw, r)
		return rw
	}

	if rw := do("GET", "/test", "", ""); rw.Code != 200 || !strings.Contains(rw.Body.String(), "password") {
		t.Fatalf("login page: %d", rw.Code)
	}
	rw := do("POST", "/test/login", "password=test", "")
	if rw.Code != 303 {
		t.Fatalf("login: %d", rw.Code)
	}
	cookie := rw.Header().Get("Set-Cookie")
	if !strings.Contains(cookie, "#user") || !strings.Contains(cookie, "HttpOnly") || !strings.Contains(cookie, "Secure") {
		t.Fatalf("cookie flags: %s", cookie)
	}
	ck := strings.Split(cookie, ";")[0]
	if rw := do("GET", "/test", "", ck); rw.Code != 200 || !strings.Contains(rw.Body.String(), "Publish") {
		t.Fatalf("announcement page: %d", rw.Code)
	}
	if rw := do("GET", "/test/deleteErrors", "", ck); rw.Code != 405 {
		t.Fatalf("GET deleteErrors should be 405, got %d", rw.Code)
	}
	if rw := do("PUT", "/test/deleteErrors", "", ck); rw.Code != 200 {
		t.Fatalf("PUT deleteErrors should be 200, got %d", rw.Code)
	}
	if rw := do("GET", "/test/logout", "", ck); rw.Code != 405 {
		t.Fatalf("GET logout should be 405, got %d", rw.Code)
	}
	if rw := do("POST", "/test", "target=publish&dsgvo=1&subject=hi&message="+strings.Repeat("a", 1<<20), ck); rw.Code != 413 {
		t.Fatalf("oversized publish should be 413, got %d", rw.Code)
	}
	if rw := do("POST", "/test", "target=publish&dsgvo=1&subject=hi&message=hello", ck); rw.Code != 303 {
		t.Fatalf("publish should be 303, got %d", rw.Code)
	}
	if rw := do("POST", "/test", "target=fake", ck); rw.Code != 403 {
		t.Fatalf("user must not change plugin config, got %d", rw.Code)
	}
	rw = do("POST", "/test/login", "password=admin", "")
	if rw.Code != 303 {
		t.Fatalf("admin login: %d", rw.Code)
	}
	adminCookie := strings.Split(rw.Header().Get("Set-Cookie"), ";")[0]
	if rw := do("POST", "/test", "target=fake", adminCookie); rw.Code != 303 {
		t.Fatalf("admin plugin config change should redirect, got %d", rw.Code)
	}
	if n := atomic.LoadInt32(changed); n != 1 {
		t.Fatalf("ProcessConfigChange should have been called exactly once, got %d", n)
	}
	if rw := do("POST", "/test/logout", "", ck); rw.Code != 303 {
		t.Fatalf("logout: %d", rw.Code)
	}
	if rw := do("GET", "/test", "", ck); !strings.Contains(rw.Body.String(), "password") {
		t.Fatal("session should be revoked after logout")
	}
}
