package pod

// config_fill.go — `charly config fill`: run a deployment's fill plan (D-PULL-1) in its running
// container. `charly config` writes the plan; the deployment's unit runs this once the container is
// up. Each mount's rows run in order through the sdk's one executor, under the volume node's lock.
// A `background: true` row is handed to a transient unit, so it holds no start.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/opencharly/sdk/deploykit"
	"github.com/opencharly/sdk/kit"
	"github.com/opencharly/spec/poll"
	"github.com/opencharly/spec/spec"
	"github.com/opencharly/spec/storeroot"
)

// ConfigFillCmd runs the fill plan of a running deployment.
type ConfigFillCmd struct {
	Box        string `arg:"" help:"Box name"`
	Instance   string `short:"i" name:"instance" help:"Instance name"`
	Background bool   `name:"background" help:"Run the background rows too, and wait for them"`
}

func (c *ConfigFillCmd) Run() error {
	return runConfigFill(cmdCtx, c.Box, c.Instance, c.Background)
}

const (
	// fillServiceInterval paces the wait for a service; the row's `timeout:` is its deadline.
	fillServiceInterval = 1 * time.Second
	// fillServicePerAttempt bounds one status call, so a hung engine cannot take the deadline.
	fillServicePerAttempt = 10 * time.Second
)

func runConfigFill(ctx context.Context, box, instance string, background bool) error {
	stateDir, err := storeroot.Dir(storeroot.RootState)
	if err != nil {
		return fmt.Errorf("resolve the state root: %w", err)
	}
	boxName := kit.ResolveBoxName(box)
	container := kit.ContainerNameInstance(boxName, instance)
	plan, err := deploykit.ReadMountFillPlan(stateDir, container)
	if err != nil {
		return err
	}
	rt, err := kit.ResolveRuntime()
	if err != nil {
		return err
	}
	sel, err := resolvePodSelectionFor(boxName, instance, rt)
	if err != nil {
		return err
	}
	if !kit.ContainerRunning(string(sel.Engine()), container) {
		return fmt.Errorf("container %s is not running", container)
	}
	deferred := false
	for _, mount := range plan.Mounts {
		rows := mount.Pull
		if !background {
			var later bool
			if rows, later, err = foregroundRows(mount.Pull); err != nil {
				return fmt.Errorf("volume %s: %w", mount.Volume, err)
			}
			deferred = deferred || later
		}
		if len(rows) == 0 {
			continue
		}
		env := deploykit.VenueVolumePullEnv(deploykit.PullEnv{
			LockRoot:   stateDir,
			Logf:       func(format string, args ...any) { fmt.Fprintf(os.Stderr, format+"\n", args...) },
			RunCommand: containerCommand(sel.binary(), container),
			WaitService: func(ctx context.Context, service string) error {
				return waitServiceRunning(ctx, box, instance, service)
			},
		}, deploykit.VenueVolume{Engine: string(sel.Engine()), Container: container, Path: mount.Path, Name: mount.Volume})
		run, err := deploykit.RunVolumePull(ctx, deploykit.VolumePullRequest{VolumeName: mount.Volume, Entries: rows, Env: env})
		if err := errors.Join(err, run.Wait(ctx)); err != nil {
			return fmt.Errorf("volume %s: %w", mount.Volume, err)
		}
	}
	if !deferred {
		return nil
	}
	return startBackgroundFill(box, instance)
}

// foregroundRows is the rows that hold the start, and whether a background row was left out.
func foregroundRows(rows []spec.Pull) (now []spec.Pull, later bool, err error) {
	for _, row := range rows {
		alt, arm, err := deploykit.DecodePull(row)
		if err != nil {
			return nil, false, err
		}
		if arm == deploykit.PullCommand && alt.Command.Background {
			later = true
			continue
		}
		now = append(now, row)
	}
	return now, later, nil
}

// containerCommand runs a row's command, or its `unless:` guard, in the container.
func containerCommand(engine, container string) func(context.Context, string, string) (string, string, int, error) {
	return func(ctx context.Context, command, runAs string) (string, string, int, error) {
		args := []string{"exec"}
		if runAs != "" {
			args = append(args, "--user", runAs)
		}
		cmd := exec.CommandContext(ctx, engine, append(args, container, "sh", "-c", command)...)
		var out, errb bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errb
		err := cmd.Run()
		var exit *exec.ExitError
		if errors.As(err, &exit) && ctx.Err() == nil {
			return out.String(), errb.String(), exit.ExitCode(), nil
		}
		if err != nil {
			return out.String(), errb.String(), -1, err
		}
		return out.String(), errb.String(), 0, nil
	}
}

// waitServiceRunning waits until the box's init reports the service running, within ctx, which
// carries the row's `timeout:`.
func waitServiceRunning(ctx context.Context, box, instance, service string) error {
	deadline, ok := ctx.Deadline()
	if !ok {
		return fmt.Errorf("waiting for service %q needs a deadline", service)
	}
	return poll.PollUntil(ctx, serviceWaitConfig(service, time.Until(deadline)), func(actx context.Context) (bool, float64, error) {
		argv, err := buildServiceArgv(actx, box, instance, "status", "")
		if err != nil {
			return false, 0, err
		}
		out, err := exec.CommandContext(actx, argv[0], append(argv[1:], service)...).Output()
		return serviceRunning(string(out), service, err), 0, nil
	})
}

// serviceWaitConfig is the poll policy of the wait for one service, within the row's time.
func serviceWaitConfig(service string, limit time.Duration) poll.PollConfig {
	return poll.PollConfig{Name: "service running " + service, Interval: fillServiceInterval, PerAttempt: fillServicePerAttempt, AbsoluteCap: limit}
}

// serviceRunning judges one `status <service>` run. A supervisor table names the state, and its
// exit status is 0 for a service still starting; a tool that prints no table says it by its exit.
func serviceRunning(output, service string, runErr error) bool {
	rows, ok := parseServiceStatusRows(strings.TrimSpace(output))
	if !ok {
		return runErr == nil
	}
	for _, row := range rows {
		if row.name == service {
			return row.state == "RUNNING"
		}
	}
	return false
}

// startBackgroundFill runs the whole plan again in a transient unit, which carries the charly
// variables of this run; rows already satisfied are skipped by their guard or their file.
func startBackgroundFill(box, instance string) error {
	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve the charly binary: %w", err)
	}
	args := []string{"--user", "--collect", "--quiet"}
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "CHARLY_") {
			args = append(args, "--setenv="+entry)
		}
	}
	args = append(args, self, "config", "fill", box, "--background")
	if instance != "" {
		args = append(args, "-i", instance)
	}
	if out, err := exec.Command("systemd-run", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("starting the background fill: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
