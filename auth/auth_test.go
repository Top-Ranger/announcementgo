package auth

import (
	"path/filepath"
	"testing"
	"time"

	_ "github.com/Top-Ranger/announcementgo/datasafe"
	"github.com/Top-Ranger/announcementgo/registry"
)

func setup(t *testing.T) {
	t.Chdir(t.TempDir())
	ds, ok := registry.GetDataSafe("file")
	if !ok {
		t.Fatal("no file datasafe")
	}
	if err := ds.InitialiseDatasafe([]byte(filepath.Join(t.TempDir(), "data"))); err != nil {
		t.Fatal(err)
	}
	registry.CurrentDataSafe = ds
	if err := Initialise(); err != nil {
		t.Fatal(err)
	}
}

func TestSessionAndCaptcha(t *testing.T) {
	setup(t)

	tok, err := CreateSession("k", true, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if admin, ok := VerifySession(tok, "k", time.Now()); !ok || !admin {
		t.Fatal("session should verify as admin")
	}
	if _, ok := VerifySession(tok, "other", time.Now()); ok {
		t.Fatal("session must not verify for another key")
	}
	if _, ok := VerifySession(tok, "k", time.Now().Add(2*time.Hour)); ok {
		t.Fatal("expired session must not verify")
	}
	if err := RevokeSession(tok); err != nil {
		t.Fatal(err)
	}
	if _, ok := VerifySession(tok, "k", time.Now()); ok {
		t.Fatal("revoked session must not verify")
	}

	id, c, err := CreateCaptcha(time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyCaptcha(id, c, time.Now()) {
		t.Fatal("captcha should verify")
	}
	if VerifyCaptcha(id, c, time.Now()) {
		t.Fatal("captcha must be single-use")
	}
	if VerifyCaptcha(id, "wrong", time.Now()) {
		t.Fatal("wrong captcha must not verify")
	}
}

func TestCleanupExpired(t *testing.T) {
	setup(t)

	tok, err := CreateSession("k", false, -time.Hour) // already expired
	if err != nil {
		t.Fatal(err)
	}
	cid, cc, err := CreateCaptcha(-time.Hour) // already expired
	if err != nil {
		t.Fatal(err)
	}

	if err := CleanupExpired(time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, ok := VerifySession(tok, "k", time.Now()); ok {
		t.Fatal("expired session should be cleaned")
	}
	if VerifyCaptcha(cid, cc, time.Now()) {
		t.Fatal("expired captcha should be cleaned")
	}

	// The pruned state must also be persisted: reload from the DataSafe and check again.
	mutex.Lock()
	loaded = false
	sessions = make(map[string]session)
	captchas = make(map[string]captchaEntry)
	mutex.Unlock()
	if err := Initialise(); err != nil {
		t.Fatal(err)
	}
	if _, ok := VerifySession(tok, "k", time.Now()); ok {
		t.Fatal("expired session should be gone from the persisted store")
	}
}
