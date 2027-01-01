// HYDRA-UMC-NODE-HEALING - command line tests
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
//
// The binary is built once and run as an operator would: -check-config and the refusal of an open
// status endpoint are decisions of main(), not of a package.
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/JuanenRac/HYDRA-UMC-NODE-HEALING/src/config"
	"github.com/JuanenRac/HYDRA-UMC-NODE-HEALING/src/watchdog"
)

func buildBinary(t *testing.T) string {
	t.Helper()
	name := "node-healing-under-test"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	binary := filepath.Join(t.TempDir(), name)
	build := exec.Command("go", "build", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, output)
	}
	return binary
}

func run(t *testing.T, binary string, args ...string) (string, int) {
	t.Helper()
	command := exec.Command(binary, args...)
	command.Env = append(os.Environ(), "STATUS_TOKEN=", "ORCHESTRATOR_TOKEN=")
	output, err := command.CombinedOutput()
	code := 0
	if err != nil {
		exitErr, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("running the binary: %v", err)
		}
		code = exitErr.ExitCode()
	}
	return string(output), code
}

func TestCheckConfigValidatesTheRegistryAndExits(t *testing.T) {
	binary := buildBinary(t)
	dir := t.TempDir()
	good := filepath.Join(dir, "good.json")
	if err := os.WriteFile(good, []byte(`[{"name":"a","healthUrl":"http://127.0.0.1:9/health","dispatchNode":"cell-1"},{"name":"b","address":"127.0.0.1:50100"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	output, code := run(t, binary, "-nodes", good, "-check-config")
	if code != 0 || !strings.Contains(output, "CONFIG=PASS 2 node(s): 1 over HTTP, 1 over gRPC, 1 with a dispatchNode") {
		t.Fatalf("good registry: exit %d\n%s", code, output)
	}
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`[{"name":"a"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	output, code = run(t, binary, "-nodes", bad, "-check-config")
	if code == 0 || !strings.Contains(output, "CONFIG=FAIL") {
		t.Fatalf("bad registry: exit %d\n%s", code, output)
	}
	output, code = run(t, binary, "-nodes", filepath.Join(dir, "missing.json"), "-check-config")
	if code == 0 || !strings.Contains(output, "CONFIG=FAIL") {
		t.Fatalf("missing registry: exit %d\n%s", code, output)
	}
}

func TestCheckConfigSaysWhenNoNodeCanBeRecovered(t *testing.T) {
	binary := buildBinary(t)
	registry := filepath.Join(t.TempDir(), "nodes.json")
	if err := os.WriteFile(registry, []byte(`[{"name":"a","healthUrl":"http://127.0.0.1:9/health","dispatchNode":"cell-1"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	output, code := run(t, binary, "-nodes", registry, "-check-config")
	if code != 0 || !strings.Contains(output, "cannot recover any node") {
		t.Fatalf("exit %d\n%s", code, output)
	}
}

func TestAnOpenStatusEndpointIsRefusedWithoutAToken(t *testing.T) {
	binary := buildBinary(t)
	registry := filepath.Join(t.TempDir(), "nodes.json")
	if err := os.WriteFile(registry, []byte(`[{"name":"a","healthUrl":"http://127.0.0.1:9/health"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	output, code := run(t, binary, "-nodes", registry, "-listen", "0.0.0.0:9190")
	if code == 0 || !strings.Contains(output, "not loopback") {
		t.Fatalf("exit %d\n%s", code, output)
	}
}

func TestMissionTopicFallsBackToTheStateTopic(t *testing.T) {
	if got := missionTopic(""); got != watchdog.MissionStateTopic {
		t.Fatalf("an empty topic must use %q, got %q", watchdog.MissionStateTopic, got)
	}
	if got := missionTopic("plant/jobs/state"); got != "plant/jobs/state" {
		t.Fatalf("a configured topic must be kept, got %q", got)
	}
	if got := missionTopic(" "); got != " " {
		t.Fatalf("only the empty string selects the default, got %q", got)
	}
}

func TestOnOffSpellsTheSwitch(t *testing.T) {
	if onOff(true) != "on" || onOff(false) != "off" {
		t.Fatalf("onOff = %q / %q", onOff(true), onOff(false))
	}
}

func TestEveryExampleFileLoadsAsItIs(t *testing.T) {
	root := "."
	if _, err := watchdog.LoadFencingConfig(filepath.Join(root, "fencing.example.json")); err != nil {
		t.Errorf("fencing.example.json: %v", err)
	}
	if _, err := watchdog.LoadEventsConfig(filepath.Join(root, "events.example.json")); err != nil {
		t.Errorf("events.example.json: %v", err)
	}
	if _, err := config.LoadNodes(filepath.Join(root, "nodes.example.json")); err != nil {
		t.Errorf("nodes.example.json: %v", err)
	}
}

func TestAByteOrderMarkDoesNotStopTheStart(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, append([]byte{0xef, 0xbb, 0xbf}, text...), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if _, err := watchdog.LoadFencingConfig(write("f.json", `{"enabled": false}`)); err != nil {
		t.Errorf("fencing: %v", err)
	}
	if _, err := watchdog.LoadEventsConfig(write("e.json", `{}`)); err != nil {
		t.Errorf("events: %v", err)
	}
	if _, err := config.LoadNodes(write("n.json", `[{"name":"a","healthUrl":"http://127.0.0.1:9/health"}]`)); err != nil {
		t.Errorf("nodes: %v", err)
	}
}
