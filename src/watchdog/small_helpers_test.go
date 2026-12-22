// HYDRA-UMC-NODE-HEALING - watchdog package: small_helpers_test.go
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
//
// Edge cases of the small helpers of the recovery and snapshot code.
package watchdog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRestoreWindowIsTheLongerOfTheCooldownAndTheBudgetWindow(t *testing.T) {
	for _, c := range []struct{ cooldown, budget, want time.Duration }{
		{0, 0, 0},
		{time.Minute, 10 * time.Minute, 10 * time.Minute},
		{10 * time.Minute, time.Minute, 10 * time.Minute},
		{5 * time.Minute, 5 * time.Minute, 5 * time.Minute},
	} {
		policy := RecoveryPolicy{Cooldown: c.cooldown, BudgetWindow: c.budget}
		if got := policy.RestoreWindow(); got != c.want {
			t.Fatalf("cooldown %v budget %v: got %v, want %v", c.cooldown, c.budget, got, c.want)
		}
	}
}

func TestHashFileGivesTheSHA256OrNothing(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "state.json")
	if err := os.WriteFile(path, []byte("abc"), 0o640); err != nil {
		t.Fatal(err)
	}
	const abc = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if got := HashFile(path); got != abc {
		t.Fatalf("HashFile = %q, want %q", got, abc)
	}
	empty := filepath.Join(directory, "empty")
	if err := os.WriteFile(empty, nil, 0o640); err != nil {
		t.Fatal(err)
	}
	if got := HashFile(empty); got != "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
		t.Fatalf("the hash of an empty file is not the SHA-256 of nothing: %q", got)
	}
	if got := HashFile(filepath.Join(directory, "missing")); got != "" {
		t.Fatalf("a file that cannot be read has no hash, got %q", got)
	}
	if got := HashFile(directory); got != "" {
		t.Fatalf("a directory has no hash, got %q", got)
	}
}

func TestClipTextCutsOnRunesNotOnBytes(t *testing.T) {
	short := strings.Repeat("a", maxSnapshotTextLength)
	if clipText(short) != short {
		t.Fatal("a text at the limit must stay whole")
	}
	if got := clipText(short + "b"); got != short {
		t.Fatalf("one rune over the limit must be cut, got %d runes", len([]rune(got)))
	}
	wide := strings.Repeat("\u00e9", maxSnapshotTextLength+5)
	got := clipText(wide)
	if len([]rune(got)) != maxSnapshotTextLength || strings.ContainsRune(got, '\ufffd') {
		t.Fatalf("a multi-byte text must be cut between characters, got %d runes", len([]rune(got)))
	}
	if clipText("") != "" {
		t.Fatal("empty stays empty")
	}
}
