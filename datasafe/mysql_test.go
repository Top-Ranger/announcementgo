// SPDX-License-Identifier: Apache-2.0
// Copyright 2021,2022 Marcus Soll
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
	"strings"
	"testing"
)

func TestNormalizeDSNAddsUtf8mb4(t *testing.T) {
	dsn, err := normalizeDSN("announcementgo:secret@/announcementgo?parseTime=true")
	if err != nil {
		t.Fatalf("normalizeDSN failed: %v", err)
	}
	if !strings.Contains(dsn, "collation="+utf8mb4Collation) {
		t.Errorf("expected forced collation %s in DSN, got: %s", utf8mb4Collation, dsn)
	}
	if !strings.Contains(dsn, "parseTime=true") {
		t.Errorf("parseTime=true was lost, got: %s", dsn)
	}
	if strings.Contains(dsn, "charset=") {
		t.Errorf("unexpected charset param added, got: %s", dsn)
	}
}

func TestNormalizeDSNWithoutParams(t *testing.T) {
	dsn, err := normalizeDSN("announcementgo:secret@/announcementgo")
	if err != nil {
		t.Fatalf("normalizeDSN failed: %v", err)
	}
	if !strings.Contains(dsn, "collation="+utf8mb4Collation) {
		t.Errorf("expected forced collation %s in DSN, got: %s", utf8mb4Collation, dsn)
	}
}

func TestNormalizeDSNRespectsExplicitCharset(t *testing.T) {
	dsn, err := normalizeDSN("announcementgo:secret@/announcementgo?parseTime=true&charset=utf8mb4")
	if err != nil {
		t.Fatalf("normalizeDSN failed: %v", err)
	}
	if !strings.Contains(dsn, "charset=utf8mb4") {
		t.Errorf("explicit charset was changed, got: %s", dsn)
	}
	if strings.Contains(dsn, "collation=") {
		t.Errorf("collation must not be forced when charset is set, got: %s", dsn)
	}
}

func TestNormalizeDSNRespectsExplicitCollation(t *testing.T) {
	dsn, err := normalizeDSN("announcementgo:secret@/announcementgo?parseTime=true&collation=utf8mb4_0900_ai_ci")
	if err != nil {
		t.Fatalf("normalizeDSN failed: %v", err)
	}
	if !strings.Contains(dsn, "collation=utf8mb4_0900_ai_ci") {
		t.Errorf("explicit collation was changed, got: %s", dsn)
	}
}

func TestNormalizeDSNInvalid(t *testing.T) {
	_, err := normalizeDSN("announcementgo:secret@/announcementgo?parseTime=maybe")
	if err == nil {
		t.Error("expected error for invalid DSN, got nil")
	}
}

func TestInitialiseDatasafeNormalizesDSN(t *testing.T) {
	m := new(mysql)
	err := m.InitialiseDatasafe([]byte("announcementgo:secret@/announcementgo?parseTime=true"))
	if err != nil {
		t.Fatalf("InitialiseDatasafe failed: %v", err)
	}
	if !strings.Contains(m.dsn, "collation="+utf8mb4Collation) {
		t.Errorf("expected forced collation %s in stored DSN, got: %s", utf8mb4Collation, m.dsn)
	}
}
