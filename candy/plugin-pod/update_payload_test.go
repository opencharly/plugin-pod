package pod

import "testing"

// A check bed's update carries its flag to the host, so the rebuild re-applies the deployment as
// the bed's own deploy and installs the build under test again (D-CHK-4).
func TestUpdatePayloadCarriesTheBedFlag(t *testing.T) {
	p := (&UpdateCmd{Box: "check-cachyos-core", Tag: "2026.338.1804", Build: true, DevLocalPkg: true}).payload()
	if !p.DevLocalPkg || !p.Build || p.Tag != "2026.338.1804" {
		t.Errorf("payload = %+v, want the bed flag with the image choices", p)
	}
	if op := (&UpdateCmd{Box: "web"}).payload(); op.DevLocalPkg {
		t.Errorf("an operator update sent the bed flag: %+v", op)
	}
}
