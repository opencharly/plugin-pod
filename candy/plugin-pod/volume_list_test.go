package pod

import "testing"

func TestFormatVolume(t *testing.T) {
	if got, want := formatVolume("charly-app-data", "/srv/data"), "charly-app-data\t/srv/data"; got != want {
		t.Errorf("formatVolume = %q, want %q", got, want)
	}
}
