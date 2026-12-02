package pod

import (
	"testing"

	"github.com/alecthomas/kong"
)

// `charly start` and `charly config` take the D-PUB CLI layer as repeatable `--publish
// <endpoint>=<port|auto>[@<address>]` flags; the retired `-p host:container` remap is gone.
func TestStartAndConfigTakePublishFlags(t *testing.T) {
	var cli struct {
		Start  StartCmd       `cmd:""`
		Config ConfigSetupCmd `cmd:""`
	}
	p, err := kong.New(&cli)
	if err != nil {
		t.Fatalf("kong.New: %v", err)
	}
	if _, err := p.Parse([]string{"start", "jupyter", "--publish", "web=8888", "--publish", "api=auto@0.0.0.0"}); err != nil {
		t.Fatalf("start --publish: %v", err)
	}
	if got := cli.Start.Publish; len(got) != 2 || got[0] != "web=8888" || got[1] != "api=auto@0.0.0.0" {
		t.Fatalf("start Publish = %q", got)
	}
	if _, err := p.Parse([]string{"config", "jupyter", "--publish", "web="}); err != nil {
		t.Fatalf("config --publish: %v", err)
	}
	if got := cli.Config.Publish; len(got) != 1 || got[0] != "web=" {
		t.Fatalf("config Publish = %q", got)
	}
	if _, err := p.Parse([]string{"start", "jupyter", "-p", "8888:8888"}); err == nil {
		t.Fatal("the retired -p flag must be refused")
	}
}
