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

package helper

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// GetMailMessageID returns a valid email message-id which is with the highest probability globally unique.
// It can fail, in that case the returned string is empty.
func GetMailMessageID() (string, error) {
	rnd := make([]byte, 12)
	if _, err := rand.Read(rnd); err != nil {
		return "", err
	}
	return "<" + time.Now().Format("2006.01.02.15.04.05") + "." + hex.EncodeToString(rnd) + "@announcementgo>", nil
}
