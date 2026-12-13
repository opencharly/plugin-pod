package pod

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/opencharly/spec/poll"
	"github.com/opencharly/spec/spec"
)

// A service still starting is not running, though the supervisor's status exits 0 for it.
func TestServiceRunning(t *testing.T) {
	for name, c := range map[string]struct {
		out  string
		err  error
		want bool
	}{
		"running":            {out: "api   RUNNING   pid 4, uptime 0:00:01", want: true},
		"starting":           {out: "api   STARTING"},
		"stopped":            {out: "api   STOPPED   Dec 13", err: errors.New("exit status 3")},
		"another service":    {out: "db    RUNNING   pid 5, uptime 0:00:01"},
		"no table, exit 0":   {out: "● api.service - api\n     Active: active (running)", want: true},
		"no table, exit err": {out: "Unit api.service could not be found.", err: errors.New("exit status 4")},
	} {
		if got := serviceRunning(c.out, "api", c.err); got != c.want {
			t.Errorf("%s: serviceRunning = %v, want %v", name, got, c.want)
		}
	}
}

// Only a background command row is left out of the run that holds the start; order is kept.
func TestForegroundRows(t *testing.T) {
	command := func(name string, background bool) spec.Pull {
		return spec.Pull{"command": name, "guard": map[string]any{"creates": "/data/" + name}, "background": background}
	}
	rows := []spec.Pull{{"url": "https://example.org/x"}, command("big", true), command("small", false)}
	now, later, err := foregroundRows(rows)
	if err != nil || !later || len(now) != 2 || now[0]["url"] == nil || now[1]["command"] != "small" {
		t.Fatalf("foregroundRows = %v, later=%v, %v; want the url and the small command, with a row left", now, later, err)
	}
}

// The wait's poll policy is one the poll primitive accepts and runs.
func TestServiceWaitConfig(t *testing.T) {
	ran := false
	err := poll.PollUntil(context.Background(), serviceWaitConfig("api", time.Minute), func(context.Context) (bool, float64, error) {
		ran = true
		return true, 0, nil
	})
	if err != nil || !ran {
		t.Fatalf("PollUntil = %v, ran=%v; want the predicate run", err, ran)
	}
}
