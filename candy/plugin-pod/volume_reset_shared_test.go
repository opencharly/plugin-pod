package pod

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/opencharly/sdk/deploykit"
	"github.com/opencharly/spec/spec"
)

// resetFixture drives `charly volume reset` end to end against a fake engine binary: the deploy
// config and the image metadata are swapped, and every `volume rm` the verb issues is recorded.
// boxes maps an image ref to its box; a ref missing from it is an image that is not local, and the
// empty box is an image carrying no opencharly metadata.
func resetFixture(t *testing.T, deploys map[string]deploykit.DeployNode, boxes map[string]string) (removed func() string) {
	t.Helper()
	bin := t.TempDir()
	log := filepath.Join(bin, "rm.log")
	script := "#!/bin/sh\n[ \"$1 $2\" = 'volume rm' ] && echo \"$3\" >> " + log + "\nexit 0\n"
	if err := os.WriteFile(filepath.Join(bin, "podman"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("CHARLY_CONFIG_HOME", t.TempDir())
	t.Setenv("CHARLY_RUN_ENGINE", "podman")

	swapLoadPodDeployConfig(t, &deploykit.DeployConfig{Deploy: deploys})
	orig := deploykit.ExtractMetadata
	t.Cleanup(func() { deploykit.ExtractMetadata = orig })
	deploykit.ExtractMetadata = func(_, ref string) (*spec.BoxMetadata, error) {
		box, ok := boxes[ref]
		if !ok {
			return nil, spec.ErrImageNotLocal
		}
		if box == "" {
			return nil, nil
		}
		return &spec.BoxMetadata{Box: box}, nil
	}
	return func() string {
		out, err := os.ReadFile(log)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
}

// The data-loss path of opencharly/plugin-pod#39: deployments of one image box under unrelated
// names all mount the box's shared volume, so a reset through any one of them must refuse.
func TestVolumeReset_SharedRefusesDeploymentsOfTheBoxByAnyName(t *testing.T) {
	removed := resetFixture(t, map[string]deploykit.DeployNode{
		"spk-y":     {Image: "spkvol-box"},
		"spk-plain": {Image: "spkvol-box"},
		"spk-enc-a": {Image: "spkvol-box", ResolvedImage: "spk-enc-a-overlay:1"},
		"spk-x/two": {Image: "spkvol-box"},
		"unrelated": {Image: "other-box"},
		"a-vm":      {Target: "vm"},
	}, map[string]string{"spkvol-box": "spkvol-box", "spk-enc-a-overlay:1": "spkvol-box", "other-box": "other-box"})

	err := (&VolumeResetCmd{Box: "spk-y", Name: "store", Shared: true}).Run()
	if err == nil || !strings.Contains(err.Error(), "(spk-enc-a, spk-plain, spk-x/two)") {
		t.Errorf("reset error = %v, want a refusal naming exactly the other deployments of spkvol-box", err)
	}
	if got := removed(); got != "" {
		t.Errorf("removed %q, want nothing: other deployments of the box mount it", got)
	}
}

// A deployment whose name starts with the box's name but runs another box mounts nothing of it,
// and neither does a plain image without opencharly metadata.
func TestVolumeReset_SharedIgnoresDeploymentsOfOtherBoxes(t *testing.T) {
	removed := resetFixture(t, map[string]deploykit.DeployNode{
		"app":     {Image: "app"},
		"app/two": {Image: "other-box"},
		"plain":   {Image: "docker.io/library/nginx"},
	}, map[string]string{"app": "app", "other-box": "other-box", "docker.io/library/nginx": ""})

	if err := (&VolumeResetCmd{Box: "app", Name: "store", Shared: true}).Run(); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if got := removed(); got != "charly-shared-app-store" {
		t.Errorf("removed %q, want charly-shared-app-store", got)
	}
}

// Fail closed: a deployment whose box cannot be read may mount the volume.
func TestVolumeReset_SharedRefusesWhenADeploymentImageIsUnreadable(t *testing.T) {
	removed := resetFixture(t, map[string]deploykit.DeployNode{
		"app":   {Image: "app"},
		"stale": {Image: "pruned:1"},
	}, map[string]string{"app": "app"})

	err := (&VolumeResetCmd{Box: "app", Name: "store", Shared: true}).Run()
	if !errors.Is(err, spec.ErrImageNotLocal) || !strings.Contains(err.Error(), "stale") {
		t.Errorf("reset error = %v, want a refusal naming the unreadable deployment", err)
	}
	if got := removed(); got != "" {
		t.Errorf("removed %q, want nothing", got)
	}
}

// The full realized name of a shared volume must not get past the check by leaving out --shared.
func TestVolumeReset_FullSharedNameNeedsShared(t *testing.T) {
	removed := resetFixture(t, map[string]deploykit.DeployNode{
		"app":    {Image: "app"},
		"second": {Image: "app"},
	}, map[string]string{"app": "app"})

	err := (&VolumeResetCmd{Box: "app", Name: "charly-shared-app-store"}).Run()
	if err == nil || !strings.Contains(err.Error(), "--shared") {
		t.Errorf("reset error = %v, want a refusal pointing at --shared", err)
	}
	if got := removed(); got != "" {
		t.Errorf("removed %q, want nothing", got)
	}
}
