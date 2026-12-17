package pod

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/opencharly/sdk/deploykit"
	"github.com/opencharly/spec/spec"
)

// TestRemoveInnerVolumeStorage_DeletesOnlyInnerNodes pins D-VOL-5 through the D-VOL-3 mapping:
// the deployment's bind, custom-host (bind and encrypted), encrypted and engine-backed inner
// nodes lose their storage; a named top-level volume node stays.
func TestRemoveInnerVolumeStorage_DeletesOnlyInnerNodes(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CHARLY_DATA_HOME", filepath.Join(root, "data"))
	t.Setenv("CHARLY_RUNTIME_DIR", filepath.Join(root, "run"))
	hostDir := filepath.Join(root, "hosted")
	vaultHostDir := filepath.Join(root, "vault-hosted")
	dc := &deploykit.DeployConfig{Deploy: map[string]deploykit.DeployNode{
		"app": {Mount: map[string]spec.Mount{
			"data":        {},
			"vault":       {Type: deploykit.VolumeBackingEncrypted},
			"vaultHost":   {Type: deploykit.VolumeBackingEncrypted, Host: spec.HostPath(vaultHostDir)},
			"cache":       {Type: deploykit.VolumeBackingNamed},
			"store":       {Name: "shared-store"},
			"hosted":      {Host: spec.HostPath(hostDir)},
			"hostedToken": {Host: "$CHARLY_DATA_HOME/hosted-token"},
		}},
	}}
	swapLoadEncDeployConfig(t, dc)

	bindDir := filepath.Join(root, "data", "volume", "app--data")
	vaultCipher := filepath.Join(root, "data", "volume", "app--vault")
	vaultPlain := filepath.Join(root, "run", "volume", "app--vault")
	vaultHostPlain := filepath.Join(root, "run", "volume", "app--vaultHost")
	vaultHostCipher := filepath.Join(root, "data", "volume", "app--vaultHost")
	namedDir := filepath.Join(root, "data", "volume", "shared-store")
	tokenDir := filepath.Join(root, "data", "hosted-token")
	for _, dir := range []string{bindDir, vaultCipher, vaultPlain, vaultHostPlain, vaultHostCipher, namedDir, hostDir, vaultHostDir, tokenDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "marker"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	var removed []string
	origRemove := removeEngineVolumeIfPresent
	t.Cleanup(func() { removeEngineVolumeIfPresent = origRemove })
	removeEngineVolumeIfPresent = func(engine, name string) error {
		removed = append(removed, engine+":"+name)
		return nil
	}

	if err := removeInnerVolumeStorage("podman-test", "app", ""); err != nil {
		t.Fatalf("removeInnerVolumeStorage: %v", err)
	}
	for _, gone := range []string{bindDir, vaultCipher, vaultPlain, vaultHostPlain, vaultHostCipher, hostDir, vaultHostDir, tokenDir} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Errorf("inner volume storage %s survived removal (err=%v)", gone, err)
		}
	}
	if _, err := os.Stat(filepath.Join(namedDir, "marker")); err != nil {
		t.Errorf("storage %s of a named volume node was removed: %v", namedDir, err)
	}
	if want := []string{"podman-test:charly-app--cache"}; !reflect.DeepEqual(removed, want) {
		t.Errorf("engine volume removals = %v, want %v", removed, want)
	}
}

// TestRemoveInnerVolumeStorage_InstanceIdentity pins the instance realized-name rule: an
// instance's inner node is realized under the dotted deployment identity (D-NEST-4), so its
// storage is the instance's own and a sibling's directory is untouched.
func TestRemoveInnerVolumeStorage_InstanceIdentity(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CHARLY_DATA_HOME", filepath.Join(root, "data"))
	t.Setenv("CHARLY_RUNTIME_DIR", filepath.Join(root, "run"))
	dc := &deploykit.DeployConfig{Deploy: map[string]deploykit.DeployNode{
		"app/prod": {Mount: map[string]spec.Mount{"data": {}}},
	}}
	swapLoadEncDeployConfig(t, dc)

	prodDir := filepath.Join(root, "data", "volume", "app--prod--data")
	baseDir := filepath.Join(root, "data", "volume", "app--data")
	for _, dir := range []string{prodDir, baseDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := removeInnerVolumeStorage("podman-test", "app", "prod"); err != nil {
		t.Fatalf("removeInnerVolumeStorage: %v", err)
	}
	if _, err := os.Stat(prodDir); !os.IsNotExist(err) {
		t.Errorf("instance inner volume storage %s survived removal", prodDir)
	}
	if _, err := os.Stat(baseDir); err != nil {
		t.Errorf("the base deployment's storage %s was removed: %v", baseDir, err)
	}
}

// TestRemoveInnerVolumeStorage_NoEntryIsNoOp pins the orphaned-removal path: a deployment absent
// from the merged tree has no inner volume nodes to remove and is not an error.
func TestRemoveInnerVolumeStorage_NoEntryIsNoOp(t *testing.T) {
	swapLoadEncDeployConfig(t, &deploykit.DeployConfig{Deploy: map[string]deploykit.DeployNode{}})
	if err := removeInnerVolumeStorage("podman-test", "missing", ""); err != nil {
		t.Errorf("removeInnerVolumeStorage on an absent deployment: %v", err)
	}
}

// TestRemoveInnerVolumeStorage_LoadErrorPropagates pins that an unreadable merged tree fails the
// removal instead of silently leaving the inner nodes' storage behind.
func TestRemoveInnerVolumeStorage_LoadErrorPropagates(t *testing.T) {
	orig := loadEncDeployConfig
	t.Cleanup(func() { loadEncDeployConfig = orig })
	loadEncDeployConfig = func(string, string) (*deploykit.DeployConfig, error) {
		return nil, errors.New("project unreadable")
	}
	if err := removeInnerVolumeStorage("podman-test", "app", ""); err == nil {
		t.Error("removeInnerVolumeStorage succeeded with an unreadable deploy tree")
	}
}

// TestRemoveEngineVolumeIfPresent_AbsentIsOK pins the absent-volume branch: removing an engine
// volume the engine does not hold is the wanted state, while any other engine failure returns.
func TestRemoveEngineVolumeIfPresent_AbsentIsOK(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "absent.sh")
	if err := os.WriteFile(missing, []byte("#!/bin/sh\necho 'Error: no such volume' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := removeEngineVolumeIfPresent(missing, "charly-app--cache"); err != nil {
		t.Errorf("absent engine volume returned %v, want nil", err)
	}
	failing := filepath.Join(dir, "failing.sh")
	if err := os.WriteFile(failing, []byte("#!/bin/sh\necho 'Error: volume is in use' >&2\nexit 125\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := removeEngineVolumeIfPresent(failing, "charly-app--cache"); err == nil {
		t.Error("an in-use engine volume returned nil, want an error")
	}
}
