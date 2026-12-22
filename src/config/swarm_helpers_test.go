// HYDRA-UMC-NODE-HEALING - node registry from SWARM-SYNC: helper tests
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
package config

import (
	"strings"
	"testing"
)

func TestSwarmRegistryPrefixDefaultsWhenNoneIsConfigured(t *testing.T) {
	if got := (&SwarmRegistry{}).prefix(); got != defaultKeyPrefix {
		t.Fatalf("default prefix = %q, want %q", got, defaultKeyPrefix)
	}
	registry := &SwarmRegistry{Config: SwarmConfig{KeyPrefix: "plant/nodes/"}}
	if got := registry.prefix(); got != "plant/nodes/" {
		t.Fatalf("configured prefix = %q", got)
	}
}

func TestShortenKeepsTheStartOfALongKeyOnly(t *testing.T) {
	at := strings.Repeat("k", 60)
	if got := shorten(at); got != at {
		t.Fatal("a key of exactly 60 characters stays whole")
	}
	got := shorten(at + "extra")
	if got != at+"..." {
		t.Fatalf("a longer key must be cut to 60 characters and marked, got %q", got)
	}
	if shorten("") != "" {
		t.Fatal("empty stays empty")
	}
}
