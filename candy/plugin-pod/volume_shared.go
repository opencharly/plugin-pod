package pod

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/opencharly/sdk/deploykit"
	"github.com/opencharly/spec/spec"
)

// deployImageBox resolves the image box a deployment runs, so shared volumes key off the box
// (DESIGN D-VOL-3), not the deploy name. Fail closed: an unresolvable image blocks a shared
// list or reset.
func deployImageBox(boxName, instance string, engine spec.EngineName) (string, error) {
	dc, err := loadPodDeployConfig()
	if err != nil || dc == nil {
		return "", fmt.Errorf("reading the deploy config: %w", err)
	}
	entry, ok := dc.Lookup(boxName, instance)
	if !ok {
		return "", fmt.Errorf("deploy %s not found in the deploy config", spec.DeployKey(boxName, instance))
	}
	ref := entry.ResolvedImage
	if ref == "" {
		ref = entry.Image
	}
	if ref == "" {
		return "", fmt.Errorf("deploy %s has no image", spec.DeployKey(boxName, instance))
	}
	meta, err := deploykit.ExtractMetadata(string(engine), ref)
	if err != nil || meta == nil {
		return "", fmt.Errorf("reading the image metadata for %s: %w", ref, err)
	}
	return meta.Box, nil
}

// sharedVolumeNames lists the box's shared volumes (charly-shared-<box>-*).
func sharedVolumeNames(bin, imageBox string) ([]string, error) {
	prefix := deploykit.SharedVolumePrefix(imageBox)
	out, err := exec.Command(bin, "volume", "ls", "--format", "{{.Name}}", "--filter", "name="+prefix).Output()
	if err != nil {
		return nil, fmt.Errorf("listing shared volumes: %w", err)
	}
	var names []string
	for _, n := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if n != "" && strings.HasPrefix(n, prefix) {
			names = append(names, n)
		}
	}
	return names, nil
}

// printVolume prints a volume's name, mountpoint and optional suffix.
func printVolume(bin, name, suffix string) {
	mp, err := exec.Command(bin, "volume", "inspect", "--format", "{{.Mountpoint}}", name).Output()
	mount := strings.TrimSpace(string(mp))
	if err != nil {
		mount = "(mountpoint unavailable)"
	}
	fmt.Printf("%s\t%s%s\n", name, mount, suffix)
}
