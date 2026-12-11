package pod

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"

	"github.com/opencharly/sdk/deploykit"
	"github.com/opencharly/sdk/kit"
	"github.com/opencharly/spec/spec"
)

// volumeLS lists engine volume names matching a name filter. A package var so tests can fake
// the engine.
var volumeLS = func(bin, filter string) ([]string, error) {
	out, err := exec.Command(bin, "volume", "ls", "--format", "{{.Name}}", "--filter", "name="+filter).Output()
	if err != nil {
		return nil, err
	}
	var names []string
	for _, n := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if n != "" {
			names = append(names, n)
		}
	}
	return names, nil
}

// deployImageRef picks the image ref a deployment runs: the resolved (overlay) image when the
// deploy wrote one, else the authored image.
func deployImageRef(dc *deploykit.DeployConfig, boxName, instance string) (string, error) {
	if dc == nil {
		return "", fmt.Errorf("no deploy config is available")
	}
	entry, ok := dc.Lookup(boxName, instance)
	if !ok {
		return "", fmt.Errorf("deploy %s not found in the deploy config", spec.DeployKey(boxName, instance))
	}
	if entry.ResolvedImage != "" {
		return entry.ResolvedImage, nil
	}
	if entry.Image != "" {
		return entry.Image, nil
	}
	return "", fmt.Errorf("deploy %s has no image", spec.DeployKey(boxName, instance))
}

// deployImageBox resolves the image box a deployment runs, so shared volumes key off the box
// (DESIGN D-VOL-3), not the deploy name. Fail closed.
func deployImageBox(boxName, instance string, engine spec.EngineName) (string, error) {
	dc, err := loadPodDeployConfig()
	if err != nil {
		return "", fmt.Errorf("reading the deploy config: %w", err)
	}
	ref, err := deployImageRef(dc, boxName, instance)
	if err != nil {
		return "", err
	}
	meta, err := deploykit.ExtractMetadata(string(engine), ref)
	return imageBoxFromMetadata(ref, meta, err)
}

// sharedVolumeUsers returns the keys of the OTHER configured pod deployments of imageBox. Each of
// them mounts the box's shared volumes whatever it is named, so the answer comes from the box every
// deployment's image carries, never from the deploy keys (D-VOL-5). It fails closed: a deployment
// whose image cannot be read may be one of them, and every such deployment is named in the error.
// An image without opencharly metadata declares no volume and is no user.
func sharedVolumeUsers(dc *deploykit.DeployConfig, selfKey, imageBox string, rt *kit.ResolvedRuntime) ([]string, error) {
	var users []string
	var unreadable []error
	for key, node := range dc.Deploy {
		if key == selfKey || deploykit.ClassifyTarget(&node) != "pod" {
			continue
		}
		boxName, instance := spec.ParseDeployKey(key)
		meta, err := deploymentMetadata(dc, boxName, instance, rt)
		switch {
		case err != nil:
			unreadable = append(unreadable, fmt.Errorf("deployment %s: %w", key, err))
		case meta != nil && meta.Box == imageBox:
			users = append(users, key)
		}
	}
	if len(unreadable) > 0 {
		slices.SortFunc(unreadable, func(a, b error) int { return strings.Compare(a.Error(), b.Error()) })
		return nil, errors.Join(unreadable...)
	}
	slices.Sort(users)
	return users, nil
}

// deploymentMetadata reads the image metadata of one configured deployment on that deployment's
// own engine, whose image store holds it.
func deploymentMetadata(dc *deploykit.DeployConfig, boxName, instance string, rt *kit.ResolvedRuntime) (*spec.BoxMetadata, error) {
	sel, err := resolvePodSelectionFromConfig(dc, boxName, instance, rt)
	if err != nil {
		return nil, err
	}
	ref, err := deployImageRef(dc, boxName, instance)
	if err != nil {
		return nil, err
	}
	return deploykit.ExtractMetadata(string(sel.Engine()), ref)
}

// imageBoxFromMetadata turns an image inspect into the box name, keeping each failure arm its
// own message: an inspect error wraps the cause, and an empty inspect (nil, nil) names the
// missing metadata instead of rendering `%!w(<nil>)`.
func imageBoxFromMetadata(ref string, meta *spec.BoxMetadata, err error) (string, error) {
	if err != nil {
		return "", fmt.Errorf("reading the image metadata for %s: %w", ref, err)
	}
	if meta == nil {
		return "", fmt.Errorf("reading the image metadata for %s: the inspect returned no metadata", ref)
	}
	return meta.Box, nil
}

// sharedVolumeNames lists the box's shared volumes (charly-shared-<box>-*).
func sharedVolumeNames(bin, imageBox string) ([]string, error) {
	prefix := deploykit.SharedVolumePrefix(imageBox)
	names, err := volumeLS(bin, prefix)
	if err != nil {
		return nil, fmt.Errorf("listing shared volumes: %w", err)
	}
	var out []string
	for _, n := range names {
		if strings.HasPrefix(n, prefix) {
			out = append(out, n)
		}
	}
	return out, nil
}

// formatVolume renders one volume's list line.
func formatVolume(name, mount, suffix string) string {
	return name + "\t" + mount + suffix
}

// printVolume prints a volume's name, mountpoint and optional suffix.
func printVolume(bin, name, suffix string) {
	mp, err := exec.Command(bin, "volume", "inspect", "--format", "{{.Mountpoint}}", name).Output()
	mount := strings.TrimSpace(string(mp))
	if err != nil {
		mount = "(mountpoint unavailable)"
	}
	fmt.Println(formatVolume(name, mount, suffix))
}

// sharedResetTarget is the shared volume a reset names, refusing while another deployment of
// the box is configured.
func sharedResetTarget(imageBox, name string, users []string) (string, error) {
	if len(users) > 0 {
		return "", fmt.Errorf("shared volume %s is used by other deployments of the box (%s); remove them first", name, strings.Join(users, ", "))
	}
	return deploykit.SharedVolumeName(imageBox, name), nil
}
