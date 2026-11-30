package pod

import (
	"context"
	"strings"
	"testing"

	"github.com/opencharly/sdk/deploykit"
	"github.com/opencharly/spec/spec"
)

func TestDeployImageRef(t *testing.T) {
	dc := &deploykit.DeployConfig{Deploy: map[string]deploykit.DeployNode{
		"app":       {Image: "app:base"},
		"app/one":   {Image: "app:base", ResolvedImage: "app-one-overlay:hash"},
		"app/empty": {},
	}}
	if got, err := deployImageRef(dc, "app", "one"); err != nil || got != "app-one-overlay:hash" {
		t.Errorf("resolved image = %q, %v; want the overlay ref", got, err)
	}
	if got, err := deployImageRef(dc, "app", ""); err != nil || got != "app:base" {
		t.Errorf("base image = %q, %v; want the authored ref", got, err)
	}
	if _, err := deployImageRef(nil, "app", ""); err == nil || !strings.Contains(err.Error(), "no deploy config is available") {
		t.Errorf("nil deploy config = %v, want its own message (no %%!w(nil))", err)
	}
	if _, err := deployImageRef(dc, "nope", ""); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("missing deploy = %v, want 'not found'", err)
	}
	if _, err := deployImageRef(dc, "app", "empty"); err == nil || !strings.Contains(err.Error(), "no image") {
		t.Errorf("imageless deploy = %v, want 'no image'", err)
	}
}

func TestSharedVolumeNames_FiltersPrefix(t *testing.T) {
	old := volumeLS
	defer func() { volumeLS = old }()
	volumeLS = func(bin, filter string) ([]string, error) {
		return []string{"charly-shared-app-models", "charly-app-data", "charly-shared-app-other"}, nil
	}
	got, err := sharedVolumeNames("podman", "app")
	if err != nil {
		t.Fatalf("sharedVolumeNames: %v", err)
	}
	want := []string{"charly-shared-app-models", "charly-shared-app-other"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("shared volumes = %v, want %v", got, want)
	}
}

func TestFormatVolume(t *testing.T) {
	if got, want := formatVolume("charly-shared-app-models", "/var/lib/volumes/m", "\t(shared)"), "charly-shared-app-models\t/var/lib/volumes/m\t(shared)"; got != want {
		t.Errorf("formatVolume = %q, want %q", got, want)
	}
	if got, want := formatVolume("charly-app-data", "/srv/data", ""), "charly-app-data\t/srv/data"; got != want {
		t.Errorf("formatVolume = %q, want %q", got, want)
	}
}

func TestSharedResetTarget(t *testing.T) {
	got, err := sharedResetTarget("app", "models", nil)
	if err != nil || got != "charly-shared-app-models" {
		t.Errorf("sharedResetTarget = %q, %v; want the shared name", got, err)
	}
	if _, err := sharedResetTarget("app", "models", []string{"app/one"}); err == nil || !strings.Contains(err.Error(), "app/one") {
		t.Errorf("sibling reset error = %v, want it to name the sibling", err)
	}
}

// TestImageBoxFromMetadata proves each failure arm keeps its own message: an inspect error wraps
// its cause, and an empty inspect (nil, nil) names the missing metadata instead of rendering
// `%!w(<nil>)`.
func TestImageBoxFromMetadata(t *testing.T) {
	if _, err := imageBoxFromMetadata("img:1", nil, nil); err == nil || strings.Contains(err.Error(), "%!w") || !strings.Contains(err.Error(), "no metadata") {
		t.Errorf("nil metadata = %v, want its own message", err)
	}
	if _, err := imageBoxFromMetadata("img:1", nil, context.DeadlineExceeded); err == nil || !strings.Contains(err.Error(), "deadline exceeded") {
		t.Errorf("inspect error = %v, want the wrapped cause", err)
	}
	if got, err := imageBoxFromMetadata("img:1", &spec.BoxMetadata{Box: "app"}, nil); err != nil || got != "app" {
		t.Errorf("ok arm = %q, %v", got, err)
	}
}
