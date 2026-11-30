// SPDX-License-Identifier: GPL-2.0-or-later
// Copyright © 2026 t00mietum (CryptogID: ปʬϝღถɔ4რఠΔթะ9ƾǝu)

package testid

import (
	"testing"

	"github.com/t00mietum/tt-minecraft-safeserver/source/internal/kit/leakcheck"
)

// Main is a package's TestMain. It runs the tests, then fails the package if
// a goroutine is still running. CICD_NO_LEAKCHECK turns the check off.
func Main(m *testing.M) {
	leakcheck.Main(m)
}
