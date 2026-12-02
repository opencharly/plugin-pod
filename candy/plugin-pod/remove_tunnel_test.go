package pod

import (
	"testing"

	"github.com/opencharly/sdk/deploykit"
	"github.com/opencharly/spec/spec"
)

// TestDeployTunnelConfigReadsPublications pins that a pod's tunnel backend is the deployment's
// RECORDED publication (D-PUB-3) for the endpoint its scope names, not the guest port: the
// scope says 8080 (the guest port of `web`), the backend is 41235 (web's published host port).
// An unpublished deployment tunnels nothing, and a box without a tunnel has no config.
func TestDeployTunnelConfigReadsPublications(t *testing.T) {
	meta := func() *spec.BoxMetadata {
		return &spec.BoxMetadata{
			Box:      "web",
			Tunnel:   &spec.TunnelYAML{Provider: "tailscale", Public: spec.PortScope{Ports: []int{8080}}},
			Endpoint: map[string]spec.Endpoint{"web": {Port: 8080, Protocol: "http"}},
		}
	}
	dc := &deploykit.DeployConfig{Deploy: map[string]spec.DeployNode{
		"web": {Publication: map[string]spec.PublicationRecord{"web": {Address: "127.0.0.1", Port: 41235, Mode: "derived"}}},
	}}

	cfg := deployTunnelConfig(meta(), dc, "web", "")
	if cfg == nil || len(cfg.Ports) != 1 || cfg.Ports[0].BackendPort != 41235 || !cfg.Ports[0].Public {
		t.Fatalf("deployTunnelConfig = %+v, want one public backend on the published port 41235", cfg)
	}
	if cfg := deployTunnelConfig(meta(), &deploykit.DeployConfig{}, "web", ""); cfg == nil || len(cfg.Ports) != 0 {
		t.Fatalf("an unpublished deployment: deployTunnelConfig = %+v, want a config with no backends", cfg)
	}
	noTunnel := meta()
	noTunnel.Tunnel = nil
	if cfg := deployTunnelConfig(noTunnel, dc, "web", ""); cfg != nil {
		t.Fatalf("a box without a tunnel: deployTunnelConfig = %+v, want nil", cfg)
	}
}
