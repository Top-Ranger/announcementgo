// SPDX-License-Identifier: Apache-2.0
// Copyright 2020 Marcus Soll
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

package datasafe

import (
	"encoding/gob"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Top-Ranger/announcementgo/registry"
)

func newTestFile(t *testing.T) *file {
	t.Helper()
	f := &file{path: t.TempDir(), mutex: new(sync.Mutex)}
	if err := f.InitialiseDatasafe(nil); err != nil {
		t.Fatalf("InitialiseDatasafe failed: %v", err)
	}
	return f
}

func noTempFilesLeft(t *testing.T, root string) {
	t.Helper()
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(info.Name(), ".tmp-") {
			t.Errorf("leftover temporary file: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking %s failed: %v", root, err)
	}
}

func announcementsFileIsCompleteGob(t *testing.T, f *file, key string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(f.path, "announcements", key))
	if err != nil {
		t.Fatalf("reading announcement file failed: %v", err)
	}
	var a []registry.Announcement
	if err := gob.NewDecoder(strings.NewReader(string(raw))).Decode(&a); err != nil {
		t.Fatalf("announcement file is not complete/valid gob: %v", err)
	}
}

func TestFileAnnouncementRoundTrip(t *testing.T) {
	f := newTestFile(t)

	a1 := registry.Announcement{Header: "h1", Message: "m1", Time: time.Unix(1000, 0)}
	a2 := registry.Announcement{Header: "h2", Message: "m2", Time: time.Unix(2000, 0)}

	id1, err := f.SaveAnnouncement("key", a1)
	if err != nil {
		t.Fatalf("SaveAnnouncement failed: %v", err)
	}
	announcementsFileIsCompleteGob(t, f, "key")

	id2, err := f.SaveAnnouncement("key", a2)
	if err != nil {
		t.Fatalf("SaveAnnouncement failed: %v", err)
	}
	announcementsFileIsCompleteGob(t, f, "key")

	if id1 != "1" || id2 != "2" {
		t.Errorf("unexpected ids: %s, %s", id1, id2)
	}

	all, err := f.GetAllAnnouncements("key")
	if err != nil {
		t.Fatalf("GetAllAnnouncements failed: %v", err)
	}
	if len(all) != 2 || all[0] != a1 || all[1] != a2 {
		t.Errorf("unexpected announcements: %+v", all)
	}

	got, err := f.GetAnnouncement("key", "2")
	if err != nil {
		t.Fatalf("GetAnnouncement failed: %v", err)
	}
	if got != a2 {
		t.Errorf("unexpected announcement: %+v", got)
	}

	keys, err := f.GetAnnouncementKeys("key")
	if err != nil {
		t.Fatalf("GetAnnouncementKeys failed: %v", err)
	}
	if len(keys) != 2 || keys[0] != "1" || keys[1] != "2" {
		t.Errorf("unexpected keys: %v", keys)
	}

	noTempFilesLeft(t, f.path)
}

func TestFileConfigRoundTrip(t *testing.T) {
	f := newTestFile(t)

	c, err := f.GetConfig("key", "plugin")
	if err != nil || c != nil {
		t.Errorf("expected nil config for unknown key, got %v, %v", c, err)
	}

	if err := f.SetConfig("key", "plugin", []byte("first")); err != nil {
		t.Fatalf("SetConfig failed: %v", err)
	}
	if err := f.SetConfig("key", "plugin", []byte("second")); err != nil {
		t.Fatalf("SetConfig overwrite failed: %v", err)
	}

	c, err = f.GetConfig("key", "plugin")
	if err != nil {
		t.Fatalf("GetConfig failed: %v", err)
	}
	if string(c) != "second" {
		t.Errorf("unexpected config after overwrite: %q", c)
	}

	noTempFilesLeft(t, f.path)
}

func TestFileSurvivesLeftoverTempFile(t *testing.T) {
	f := newTestFile(t)

	a1 := registry.Announcement{Header: "h1", Message: "m1", Time: time.Unix(1000, 0)}
	if _, err := f.SaveAnnouncement("key", a1); err != nil {
		t.Fatalf("SaveAnnouncement failed: %v", err)
	}

	// simulate a crash during a write: a partial temporary file is left behind
	partial := filepath.Join(f.path, "announcements", ".tmp-crashed")
	if err := os.WriteFile(partial, []byte{0x1, 0x2, 0x3}, 0o600); err != nil {
		t.Fatalf("creating fake partial temp file failed: %v", err)
	}

	all, err := f.GetAllAnnouncements("key")
	if err != nil {
		t.Fatalf("GetAllAnnouncements failed despite leftover temp file: %v", err)
	}
	if len(all) != 1 || all[0] != a1 {
		t.Errorf("unexpected announcements: %+v", all)
	}

	if _, err := f.SaveAnnouncement("key", registry.Announcement{Header: "h2", Message: "m2", Time: time.Unix(2000, 0)}); err != nil {
		t.Fatalf("SaveAnnouncement after crash failed: %v", err)
	}
	announcementsFileIsCompleteGob(t, f, "key")

	all, err = f.GetAllAnnouncements("key")
	if err != nil || len(all) != 2 {
		t.Errorf("unexpected announcements after recovery: %+v, %v", all, err)
	}
}
