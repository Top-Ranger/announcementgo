// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 Marcus Soll
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	  http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package auth implements server-side sessions and single-use captchas.
// Both are stored in the current DataSafe, so they survive restarts and can be revoked.
package auth

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/gob"
	"log"
	"sync"
	"time"

	"github.com/Top-Ranger/announcementgo/registry"
)

const storeKey = "##auth"

type session struct {
	Key     string
	Admin   bool
	Expires time.Time
}

type captchaEntry struct {
	Hash    []byte
	Expires time.Time
}

var (
	mutex    sync.Mutex
	loaded   bool
	sessions = make(map[string]session)
	captchas = make(map[string]captchaEntry)

	cleanupStarted bool
)

// cleanupInterval is how often expired sessions and captchas are removed.
const cleanupInterval = 15 * time.Minute

// Initialise loads sessions and captchas from the DataSafe and starts the periodic cleanup of expired entries.
// It must be called after registry.CurrentDataSafe is set and before any other function of this package.
func Initialise() error {
	mutex.Lock()
	defer mutex.Unlock()
	if err := initialiseLocked(); err != nil {
		return err
	}
	if !cleanupStarted {
		cleanupStarted = true
		go cleanupWorker()
	}
	return nil
}

func cleanupWorker() {
	ticker := time.NewTicker(cleanupInterval)
	defer ticker.Stop()
	for now := range ticker.C {
		if err := CleanupExpired(now); err != nil {
			log.Printf("auth: cleanup of expired sessions/captchas failed: %s", err.Error())
		}
	}
}

// CleanupExpired removes all expired sessions and captchas and persists the stores if anything was removed.
func CleanupExpired(now time.Time) error {
	mutex.Lock()
	defer mutex.Unlock()
	if !loaded {
		if err := initialiseLocked(); err != nil {
			return err
		}
	}
	if !pruneLocked(now) {
		return nil
	}
	if err := saveSessionsLocked(); err != nil {
		return err
	}
	return saveCaptchasLocked()
}

// initialiseLocked loads sessions and captchas. Caller must hold mutex.
func initialiseLocked() error {
	if loaded {
		return nil
	}

	b, err := registry.CurrentDataSafe.GetConfig(storeKey, "sessions")
	if err != nil {
		return err
	}
	if len(b) != 0 {
		dec := gob.NewDecoder(bytes.NewBuffer(b))
		if err := dec.Decode(&sessions); err != nil {
			return err
		}
	}

	b, err = registry.CurrentDataSafe.GetConfig(storeKey, "captchas")
	if err != nil {
		return err
	}
	if len(b) != 0 {
		dec := gob.NewDecoder(bytes.NewBuffer(b))
		if err := dec.Decode(&captchas); err != nil {
			return err
		}
	}

	loaded = true
	if pruneLocked(time.Now()) {
		if err := saveSessionsLocked(); err != nil {
			return err
		}
		if err := saveCaptchasLocked(); err != nil {
			return err
		}
	}
	return nil
}

// pruneLocked removes expired entries and returns whether anything was removed. Caller must hold mutex.
func pruneLocked(now time.Time) bool {
	removed := false
	for id, s := range sessions {
		if now.After(s.Expires) {
			delete(sessions, id)
			removed = true
		}
	}
	for id, c := range captchas {
		if now.After(c.Expires) {
			delete(captchas, id)
			removed = true
		}
	}
	return removed
}

func saveSessionsLocked() error {
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(&sessions); err != nil {
		return err
	}
	return registry.CurrentDataSafe.SetConfig(storeKey, "sessions", buf.Bytes())
}

func saveCaptchasLocked() error {
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(&captchas); err != nil {
		return err
	}
	return registry.CurrentDataSafe.SetConfig(storeKey, "captchas", buf.Bytes())
}

// CreateSession creates a new session for the given key and returns its token.
func CreateSession(key string, admin bool, lifetime time.Duration) (string, error) {
	mutex.Lock()
	defer mutex.Unlock()
	if !loaded {
		if err := initialiseLocked(); err != nil {
			return "", err
		}
	}

	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(b)

	sessions[token] = session{Key: key, Admin: admin, Expires: time.Now().Add(lifetime)}
	if err := saveSessionsLocked(); err != nil {
		delete(sessions, token)
		return "", err
	}
	return token, nil
}

// VerifySession checks whether the token is a valid session for the given key.
// The bool admin reports whether the session has administrator rights.
func VerifySession(token, key string, now time.Time) (admin, ok bool) {
	mutex.Lock()
	defer mutex.Unlock()
	if !loaded {
		if err := initialiseLocked(); err != nil {
			return false, false
		}
	}

	s, ok := sessions[token]
	if !ok || s.Key != key || now.After(s.Expires) {
		return false, false
	}
	return s.Admin, true
}

// RevokeSession invalidates the given session token. It is a no-op for unknown tokens.
func RevokeSession(token string) error {
	mutex.Lock()
	defer mutex.Unlock()
	if !loaded {
		if err := initialiseLocked(); err != nil {
			return err
		}
	}
	if _, ok := sessions[token]; !ok {
		return nil
	}
	delete(sessions, token)
	return saveSessionsLocked()
}

// captchaSize is the size of the captcha in bytes (48 bit of entropy).
const captchaSize = 6

// CreateCaptcha creates a new single-use captcha valid for the given lifetime.
// It returns the id (to be kept secret by the server and passed to the client) and the captcha itself (to be shown to the user).
func CreateCaptcha(lifetime time.Duration) (id, captcha string, err error) {
	mutex.Lock()
	defer mutex.Unlock()
	if !loaded {
		if err := initialiseLocked(); err != nil {
			return "", "", err
		}
	}

	idBytes := make([]byte, 16)
	if _, err := rand.Read(idBytes); err != nil {
		return "", "", err
	}
	captchaBytes := make([]byte, captchaSize)
	if _, err := rand.Read(captchaBytes); err != nil {
		return "", "", err
	}

	id = base64.RawURLEncoding.EncodeToString(idBytes)
	captcha = base64.StdEncoding.EncodeToString(captchaBytes)

	h := sha256.Sum256([]byte(captcha))
	captchas[id] = captchaEntry{Hash: h[:], Expires: time.Now().Add(lifetime)}
	if err := saveCaptchasLocked(); err != nil {
		delete(captchas, id)
		return "", "", err
	}
	return id, captcha, nil
}

// VerifyCaptcha checks a captcha. Every id can only be used once, independent of the result.
func VerifyCaptcha(id, captcha string, now time.Time) bool {
	mutex.Lock()
	defer mutex.Unlock()
	if !loaded {
		if err := initialiseLocked(); err != nil {
			return false
		}
	}

	c, ok := captchas[id]
	delete(captchas, id)
	_ = saveCaptchasLocked()
	if !ok || now.After(c.Expires) {
		return false
	}
	h := sha256.Sum256([]byte(captcha))
	return subtle.ConstantTimeCompare(c.Hash, h[:]) == 1
}
