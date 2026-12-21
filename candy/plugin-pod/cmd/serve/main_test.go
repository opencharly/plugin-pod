package main

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/transport"
)

// pair is one connected pair of sockets: core's end and the file the plugin inherits (D-PROTO-2).
func pair(t *testing.T) (net.Conn, *os.File) {
	t.Helper()
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	core := os.NewFile(uintptr(fds[0]), "core")
	plugin := os.NewFile(uintptr(fds[1]), "plugin")
	conn, err := net.FileConn(core)
	if err != nil {
		t.Fatal(err)
	}
	if err := core.Close(); err != nil {
		t.Fatal(err)
	}
	return conn, plugin
}

// TestServeAnswersOnItsInheritedEndpoint builds cmd/serve, starts it as core does, with only the two
// endpoint variables in its environment, and calls describe, resolve and shutdown on it.
func TestServeAnswersOnItsInheritedEndpoint(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "plugin-pod")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	conn, served := pair(t)
	hostConn, host := pair(t)
	defer func() { _ = hostConn.Close() }()
	cmd := exec.CommandContext(t.Context(), bin, "serve")
	cmd.Env = []string{transport.PluginSocketEnv + "=3", transport.HostSocketEnv + "=4"}
	cmd.ExtraFiles = []*os.File{served, host}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = served.Close()
	_ = host.Close()
	c, err := transport.Connect(conn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()

	ctx := context.Context(t.Context())
	described, err := c.Charly.Describe(ctx, &pb.Empty{})
	if err != nil {
		t.Fatalf("describe: %v", err)
	}
	t.Logf("describe: %s", described.GetDescribe())
	resolved, err := c.Charly.Resolve(ctx, &pb.ResolveInput{
		Resolve:    []byte(`{"identity":"web","body":{"from":"box-a"},"reference":{}}`),
		HeaderJson: []byte(`{"key":"kind:pod"}`),
	})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	t.Logf("resolve: %s", resolved.GetResolve())
	if _, err := c.Charly.Shutdown(ctx, &pb.Empty{}); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("the plugin did not exit cleanly after shutdown: %v", err)
	}
}
