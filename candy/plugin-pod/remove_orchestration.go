package pod

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/opencharly/sdk/deploykit"
	"github.com/opencharly/sdk/kit"
	"github.com/opencharly/sdk/loaderkit"
	"github.com/opencharly/spec/spec"
	"github.com/opencharly/spec/storeroot"
	"gopkg.in/yaml.v3"
)

// remove_orchestration.go — the FULL `charly remove` body (Cutover B unit 2 remove-verb
// completion, option (b): full parity with the other 6 verbs). Ported VERBATIM from the former
// charly/commands.go podRemoveCmd.Run() + its runPreRemoveHook/purgeDeployArtifacts/
// resolveSidecarNames helpers, and charly/hooks.go's RunHook/removeVolumes.
//
// RDD CAUGHT A REAL LATENT BUG mid-port (not merely a test artifact — verified via a live test
// failure + full call-graph audit before accepting the "confirmed portable" framing at face
// value): sdk/deploykit.LoadDeployConfig() (and anything transitively calling it) silently
// no-ops — returns an EMPTY result, NOT an error — unless the package var deploykit.DeployStateHost
// has been populated, which happens ONLY in charly-core's OWN init() (charly/deploy_state_host.go).
// A function that "looks" portable (imports only sdk/kit + sdk/deploykit, no charly-core type)
// but transitively reaches DeployStateHost is placement-DEPENDENT: correct when compiled into the
// SAME OS process as charly-core (today's default), silently wrong (empty/ignored, no error) the
// moment it runs in a genuinely out-of-process plugin binary — exactly the class of bug the
// cycle-free loaderkit overlay reader exists to prevent for OTHER call sites; this port had
// simply not been checked against that same list yet. TWO functions below needed rerouting
// through it instead of calling deploykit directly (R3 — no new seam invented for either):
//   - resolveSidecarNames: was calling deploykit.LoadDeployConfig() raw — now goes through the
//     cycle-free loaderkit.LoadHostDeployConfigViaExecutor helper (retiring the former host
//     deploy-config loader seam).
//   - runPodRemove's engine resolution: the ONE sdk selection model
//     (resolvePodSelectionFor → deploykit.ResolvePodEngine + ResolveContainerdTarget) reads the
//     per-host overlay through the cycle-free loaderkit helper, so the deploy-entry level is
//     honoured out-of-process without ever reaching deploykit's DeployStateHost package var. The
//     former hand-rolled lookup (and the retired divergent sdk engine-lookup path) are deleted.
//
// Every OTHER deploykit/kit call in this file was individually audited against the FULL
// DeployStateHost (and sibling "*Host" seam — none other exist) call-graph and confirmed genuinely
// self-contained (pure os/exec, path/string formatting, or self-contained label parsing): RunHook,
// removeVolumes, purgeDeployArtifacts (DeployVolumePrefix/RemoveEncryptedVolumes/
// RemoveImagesByReference), kit.ResolveRuntime, every kit naming/path helper, TunnelServiceFilename/
// EncServiceFilename, ContainerImage, ExtractMetadata, and DeployKey.
//
// The credential axis (runPreRemoveHook's secret-backed hook env) resolves PLUGIN-SIDE via
// deploykit.ResolveHookSecretEnv + this plugin's own pluginCredentialAccess (verb:credential) — the
// former pod-config-hook-secret-env seam is retired (this cone's secrets seam-death). The
// registry-resugar axis (the deploy-entry cleanup) ALSO runs PLUGIN-SIDE now: the
// pod-config-clean-deploy-entry host seam (a brief host-owns-load+lock+mutate+save stopgap — the
// plugin-side whole-config deploy-state write does not fit: it persists an already-loaded, whole,
// already-mutated DeployConfig, whereas deploykit.CleanDeployEntry loads its OWN DeployConfig under
// a file lock, does the entry-removal + provides-cleanup + empty-file-delete decision internally,
// and returns nothing) was DELETED in the #55 coneC-dsh follow-up once the loader-threaded
// Primaries marshal (podMarshalNode) + the cycle-free loaderkit reader made the same write safe
// plugin-side — see cleanDeployEntry below.
//
// The arbiter-release bracket (releaseResourceClaim, gated on the host-process
// CHARLY_PREEMPT_LEASE env var a placement-agnostic plugin cannot own) stays entirely host-side,
// under the "pod-lifecycle" HostBuild op="remove" (#55 W3 A10b unified the former dedicated
// "pod-remove" kind into this one) — same shape as pod start/stop's own arbiter
// bracket (charly/arbiter_bracket.go, S3b — was substrate_lifecycle_grpc.go before the
// deploy-dispatch cluster moved). RemoveCmd.Run() (pod_cmd.go) defers a call to it as the
// LAST step, mirroring the former `defer releaseResourceClaim(...)` at the top of podRemoveCmd.Run()
// (a defer runs at function-return time regardless of path, so "call it last" here reproduces the
// exact same "always runs, after everything else" semantics).

// credServiceVNC mirrors charly/credential_plugin.go's CredServiceVNC (the VNC credential service
// name deploykit's secret helpers key the auto-generated VNC password under).
const credServiceVNC = "charly/vnc"

// runHook executes a hook script inside a running container (relocated from charly/hooks.go's
// RunHook — zero core-registry coupling, its only caller was podRemoveCmd).
func runHook(engine, containerName, hookScript string, envVars []string) error {
	if hookScript == "" {
		return nil
	}
	args := []string{"exec"}
	args = append(args, "-e", "CHARLY_CONTAINER_NAME="+containerName)
	for _, env := range envVars {
		args = append(args, "-e", env)
	}
	args = append(args, containerName, "sh", "-c", hookScript)

	cmd := exec.Command(engine, args...)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr

	fmt.Fprintf(os.Stderr, "Running hook in %s...\n", containerName)
	return cmd.Run()
}

// ownedDeployVolumes filters engine-side named-volume names down to the ones
// (boxName, instance) OWNS, consulting the live deploy config so a base deploy
// never claims a sibling instance's volumes (a base prefix is a prefix of the
// instance names, and podman's `name=` filter is a substring match). The single
// owner of the selection step shared by removeVolumes and VolumeListCmd (R3);
// pure apart from the config read, so it is unit-testable with the
// loadPodDeployConfig var seam. When the config is unreadable (the orphaned-
// deploy case) no siblings are known and the deploy's own prefix is the only
// signal, matching the pre-existing best-effort contract.
func ownedDeployVolumes(names []string, boxName, instance string) []string {
	var siblings []string
	if dc, err := loadPodDeployConfig(); err == nil {
		siblings = deploykit.SiblingVolumePrefixes(dc, boxName, instance)
	}
	var out []string
	for _, n := range names {
		if n != "" && deploykit.VolumeNameBelongsTo(n, boxName, instance, siblings) {
			out = append(out, n)
		}
	}
	return out
}

// removeVolumes removes the named volumes OWNED by this deploy (relocated from
// charly/hooks.go — zero core-registry coupling, its only caller was podRemoveCmd).
//
// The podman `name=` filter is a SUBSTRING match, and a base deploy's prefix
// (charly-<base>-) is a prefix of every sibling instance's volume name
// (charly-<base>-<instance>-<vol>). Filtering by prefix alone therefore made
// `charly remove --purge <base>` delete a live instance's volumes too — the
// sibling-safe ownedDeployVolumes filter confines the purge to this deploy's own
// volumes.
func removeVolumes(engine, boxName, instance string) {
	prefix := deploykit.DeployVolumePrefix(boxName, instance)

	out, err := exec.Command(engine, "volume", "ls", "--format", "{{.Name}}", "--filter", "name="+prefix).Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: listing volumes: %v\n", err)
		return
	}
	for _, name := range ownedDeployVolumes(strings.Split(strings.TrimSpace(string(out)), "\n"), boxName, instance) {
		rm := exec.Command(engine, "volume", "rm", name)
		rm.Stderr = os.Stderr
		if err := rm.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: removing volume %s: %v\n", name, err)
		} else {
			fmt.Fprintf(os.Stderr, "Removed volume %s\n", name)
		}
	}
}

// dropOverlayImagesByRef drops the <deploy-key>-overlay images an add_candy: overlay build
// synthesized. A package var (defaulting to kit.RemoveImagesByReference, same as
// candy/plugin-deploy-pod's own podPostTeardown already calls directly, R3) so a test can observe
// the purge WIRING — that `charly remove --purge` targets the correct `<name>-overlay` reference —
// without a live container engine (relocated from charly/commands.go, same test-observability
// pattern preserved).
var dropOverlayImagesByRef = kit.RemoveImagesByReference

// releaseRemovedDeployment lets go of what only a configured deployment holds: its mounted
// encrypted plaintext, so none of it stays readable while the inner volume node's storage is
// removed (removeInnerVolumeStorage, D-VOL-5), and its fill plan.
func releaseRemovedDeployment(boxName, instance string) error {
	name := kit.ContainerNameInstance(boxName, instance)
	if err := pluginEncUnmount(boxName, instance, ""); err != nil {
		return fmt.Errorf("unmounting the encrypted volumes of %s: %w", name, err)
	}
	stateDir, err := storeroot.Dir(storeroot.RootState)
	if err != nil {
		return fmt.Errorf("resolve the state root: %w", err)
	}
	return deploykit.WriteMountFillPlan(stateDir, name, spec.MountFillPlan{})
}

// removeInnerVolumeStorage deletes the storage of the removed deployment's inner volume nodes
// (D-VOL-5): every mount of its effective `mount:` map that names no top-level volume node. The
// effective map is the merged project and per-host tree loadEncDeployConfig reads, so the covered
// default entries (D-DEF-6) are included. The realized name and its storage are the one D-VOL-3
// mapping (RealizedVolumeName, VolumeStorageForHost); a mount's `host:` is where its implicit
// inner node is stored on this host (D-VOL-2) — the bind directory, or the encrypted store's
// cipher beside the runtime plaintext (§17.8) — so that directory is removed instead of the
// default paths. A mount naming a top-level volume node is skipped: the node has its own
// lifecycle, and an `external` one is never removed (D-VOL-5).
func removeInnerVolumeStorage(engine, boxName, instance string) error {
	dc, err := loadEncDeployConfig(boxName, instance)
	if err != nil {
		return fmt.Errorf("resolving the volume nodes of %s: %w", kit.ContainerNameInstance(boxName, instance), err)
	}
	node, ok := dc.Lookup(boxName, instance)
	if !ok || len(node.Mount) == 0 {
		return nil
	}
	identity := deploykit.DeploymentVolumeIdentity(boxName, instance)
	keys := make([]string, 0, len(node.Mount))
	for key := range node.Mount {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		mount := node.Mount[key]
		if mount.Name != nil {
			continue
		}
		realName, err := deploykit.RealizedVolumeName(identity, key, mount)
		if err != nil {
			return err
		}
		backing := mount.Type
		if backing == "" {
			backing = deploykit.DefaultVolumeBacking
		}
		if (backing == deploykit.VolumeBackingBind || backing == deploykit.VolumeBackingEncrypted) && mount.Host != "" {
			hostPath := kit.ExpandHostHome(string(mount.Host))
			if !filepath.IsAbs(hostPath) {
				return fmt.Errorf("removing volume %q: the host path %q is not absolute after expansion", realName, mount.Host)
			}
			if err := os.RemoveAll(hostPath); err != nil {
				return fmt.Errorf("removing the storage of volume %q (%s): %w", realName, hostPath, err)
			}
			fmt.Fprintf(os.Stderr, "Removed volume storage %s\n", hostPath)
			if backing == deploykit.VolumeBackingBind {
				continue
			}
			// An encrypted inner node's cipher sits at `host`, with the plaintext at the runtime
			// path (§17.8); the default data directory is removed too in case a cipher was written
			// there. Both are the encrypted store's own directories (D-VOL-3).
			storage, err := deploykit.VolumeStorageForHost(realName)
			if err != nil {
				return err
			}
			if err := os.RemoveAll(storage.DataDir); err != nil {
				return fmt.Errorf("removing the storage of volume %q (%s): %w", realName, storage.DataDir, err)
			}
			if err := os.RemoveAll(storage.EncryptedPlainDir); err != nil {
				return fmt.Errorf("removing the plaintext of volume %q (%s): %w", realName, storage.EncryptedPlainDir, err)
			}
			continue
		}
		storage, err := deploykit.VolumeStorageForHost(realName)
		if err != nil {
			return err
		}
		if backing == deploykit.VolumeBackingNamed {
			if err := removeEngineVolumeIfPresent(engine, storage.EngineVolume); err != nil {
				return err
			}
			continue
		}
		if err := os.RemoveAll(storage.DataDir); err != nil {
			return fmt.Errorf("removing the storage of volume %q (%s): %w", realName, storage.DataDir, err)
		}
		fmt.Fprintf(os.Stderr, "Removed volume storage %s\n", storage.DataDir)
		if backing == deploykit.VolumeBackingEncrypted {
			if err := os.RemoveAll(storage.EncryptedPlainDir); err != nil {
				return fmt.Errorf("removing the plaintext of volume %q (%s): %w", realName, storage.EncryptedPlainDir, err)
			}
		}
	}
	return nil
}

// removeEngineVolumeIfPresent removes one engine volume; an absent one is already the wanted
// state. Any other failure is returned so the removal never silently leaves an inner node behind.
// A package var so a unit test can observe the call without a live engine.
var removeEngineVolumeIfPresent = func(engine, name string) error {
	out, err := exec.Command(engine, "volume", "rm", name).CombinedOutput()
	if err == nil {
		fmt.Fprintf(os.Stderr, "Removed volume %s\n", name)
		return nil
	}
	if strings.Contains(string(out), "no such volume") {
		return nil
	}
	return fmt.Errorf("removing volume %s: %v: %s", name, err, strings.TrimSpace(string(out)))
}

// purgeDeployArtifacts removes everything `charly remove --purge` owns for a deploy: its named
// podman volumes, its encrypted (gocryptfs) volumes, AND the synthesized <name>-overlay images an
// add_candy: overlay build produced (relocated from charly/commands.go — zero core-registry
// coupling).
// sidecarContainerNames maps a pod's sidecar keys to the container names their quadlets produce.
// Pure, so the naming convention stays testable without touching a container engine.
func sidecarContainerNames(podBase string, sidecarNames []string) []string {
	out := make([]string, 0, len(sidecarNames))
	for _, sc := range sidecarNames {
		out = append(out, podBase+"-"+sc)
	}
	return out
}

// containerExists reports whether the engine still knows a container by that name. R3
// consolidation (K-wave 2 cone R2 bank C): delegates to the shared kit.ContainerExists; the var
// stays so the removal ordering can still be tested without a live engine. `engine` here is the
// resolved engine's binary path, idempotent through kit.ContainerExists's own resolve.
var containerExists = kit.ContainerExists

// removeContainer force-removes one container. Package var for the same reason as above.
var removeContainer = func(engine, name string) error {
	return exec.Command(engine, "rm", "-f", name).Run()
}

// ensureContainersRemoved reaps any container that outlived its systemd unit. See the call site
// for why an unreaped container becomes a permanent orphan once its quadlet file is deleted.
func ensureContainersRemoved(engine string, names []string) {
	for _, name := range names {
		if name == "" || !containerExists(engine, name) {
			continue
		}
		fmt.Fprintf(os.Stderr, "Container %s outlived its unit; removing it directly\n", name)
		if err := removeContainer(engine, name); err != nil {
			// Warn rather than fail: teardown must continue so the remaining artifacts still get
			// cleaned up, but the operator needs to know a container was left behind.
			fmt.Fprintf(os.Stderr, "Warning: removing leftover container %s: %v\n", name, err)
		}
	}
}

// removeProvisionedSecrets removes the engine-side podman secrets a deploy provisioned
// (charly-<box>-*: required, accepted and auto-generated ones, sidecars included) once the
// deploy is gone. Provisioning has had a verb since the secrets seam landed; teardown had
// none, so every removed deploy left its secret behind — indistinguishable from a live one,
// and reused ("kept (already provisioned)") by the next run of the same bed, which can mask a
// provisioning defect by carrying a stale value across runs
// (opencharly/plugin-deploy-pod#64).
//
// The credential STORE entry is deliberately NOT touched: it is host-global and may serve
// other deployments (opencharly/pod-openwebui#19), so tearing a deploy down must not erase a
// credential another deploy resolves. What dies here is this deploy's own ENGINE object.
//
// Podman secret names carry the deploy's base name and no instance ("charly-<box>-<slug>"), so
// every instance of that base name SHARES them. Removing one would break the other, so the cleanup
// refuses (and says so) while another instance is still configured.
func removeProvisionedSecrets(engine, boxName, instance string) {
	siblings, readable := siblingDeployments(boxName, instance)
	if !readable {
		fmt.Fprintf(os.Stderr, "Warning: cannot read the deploy config; leaving the podman secrets of %s untouched\n", boxName)
		return
	}
	if len(siblings) > 0 {
		fmt.Fprintf(os.Stderr, "Warning: %d other deployment(s) of %s still use its podman secrets (%s); leaving them\n",
			len(siblings), boxName, strings.Join(siblings, ", "))
		return
	}
	names := listProvisionedSecretNames(engine, boxName)
	if len(names) == 0 {
		return
	}
	secrets := make([]deploykit.CollectedSecret, 0, len(names))
	for _, n := range names {
		secrets = append(secrets, deploykit.CollectedSecret{Name: n})
	}
	removePodmanSecrets(engine, secrets)
	fmt.Fprintf(os.Stderr, "Removed %d provisioned podman secret(s) for %s\n", len(names), boxName)
}

// siblingDeployments returns the charly.yml keys of the OTHER deployments of the same base name
// ("<box>" and "<box>/<instance>") — the key the podman secrets are named by — read from the host
// deploy config, the exact source.
// Container names cannot answer this:
// the default instance's container is "charly-<box>" (no trailing dash), a named instance's is
// "charly-<box>-<instance>", and a SIDECAR of this very deploy is also "charly-<box>-<sidecar>",
// so any prefix scan either misses the default instance or mistakes our own sidecars for a
// sibling (measured: the first version of this guard did both — opencharly/plugin-pod#28).
// The second result is false when the config cannot be read; the caller must then stay
// conservative, because a shared podman secret is not recoverable.
func siblingDeployments(boxName, instance string) ([]string, bool) {
	dc, err := loadPodDeployConfig()
	if err != nil || dc == nil {
		return nil, false
	}
	var others []string
	for key := range dc.Deploy {
		if key == boxName {
			if instance != "" {
				others = append(others, key)
			}
			continue
		}
		if rest, ok := strings.CutPrefix(key, boxName+"/"); ok && rest != instance {
			others = append(others, key)
		}
	}
	sort.Strings(others)
	return others, true
}

func purgeDeployArtifacts(engine, boxName, instance string) {
	removeVolumes(engine, boxName, instance)
	// Pass the executor-loaded config explicitly: the bare deploykit.LoadDeployConfig
	// is a documented silent no-op out-of-process (plugin-pod IS out-of-process),
	// so RemoveEncryptedVolumes alone would see no siblings and over-match. Same
	// seam discipline as removeVolumes/resolveSidecarNames (R3).
	dc, _ := loadPodDeployConfig()
	deploykit.RemoveEncryptedVolumesWithConfig(boxName, instance, dc)
	dropOverlayImagesByRef(engine, spec.DeployKey(boxName, instance)+"-overlay")
}

// resolveSidecarNames returns the sorted set of sidecar key names attached to this deploy via
// charly.yml. Relocated from charly/commands.go — the per-host overlay read is now
// loaderkit.LoadHostDeployConfigViaExecutor (#55 coneC Unit C2: the cycle-free plugin-side helper
// that replaced the deleted deploykit.LoadDeployConfigViaSeam host-seam
// round-trip). The bare deploykit.LoadDeployConfig silently no-ops unless
// deploykit.DeployStateHost is set (charly-core's own init() only), so a plugin calling it
// directly would silently see no sidecars to clean up whenever NOT compiled into the charly-core
// process — the loaderkit helper drives LoadUnified over the reverse channel instead. R3 hoist
// (charly#176 round 1): the former LoadDeployConfigViaSeam itself hoisted four near-identical
// local copies (candy/plugin-fleet/ephemeral.go, candy/plugin-status/nested_tree.go,
// candy/plugin-substrate/status_flat.go, this one); the C2 helper is now the ONE shared
// implementation all four call. Kept as a thin wrapper (untested at unit level, same as every
// other overlay read — proved live by the disposable bed) around sidecarNamesFromDeployConfig,
// the pure extraction logic the ORIGINAL unit test actually exercised, kept independently
// testable without a reverse channel.
func resolveSidecarNames(boxName, instance string) []string {
	dc, err := loaderkit.LoadHostDeployConfigViaExecutor(cmdCtx, cmdExec)
	if err != nil || dc == nil {
		return nil
	}
	return sidecarNamesFromDeployConfig(dc, boxName, instance)
}

// sidecarNamesFromDeployConfig is the pure extraction logic pulled out of resolveSidecarNames so
// it stays unit-testable without a live reverse channel (see resolveSidecarNames' doc comment).
func sidecarNamesFromDeployConfig(dc *deploykit.DeployConfig, boxName, instance string) []string {
	if dc == nil {
		return nil
	}
	entry, ok := dc.Deploy[spec.DeployKey(boxName, instance)]
	if !ok || len(entry.Sidecar) == 0 {
		return nil
	}
	names := make([]string, 0, len(entry.Sidecar))
	for name := range entry.Sidecar {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// runPreRemoveHook runs pre_remove hooks (best-effort). Reads hooks from the running container's
// OCI labels; the credential-backed hook env is resolved PLUGIN-SIDE via deploykit.ResolveHookSecretEnv
// + this plugin's own pluginCredentialAccess (verb:credential — the SAME drive the enc/start path
// uses), no host seam (the former pod-config-hook-secret-env seam is retired, this cone's secrets
// seam-death).
func runPreRemoveHook(engine, containerName, boxName, instance string, cliEnv []string) {
	imageRef := kit.ContainerImage(engine, containerName)
	if imageRef == "" {
		return
	}
	meta, metaErr := deploykit.ExtractMetadata(engine, imageRef)
	if metaErr != nil || meta == nil || meta.Hook == nil || meta.Hook.PreRemove == "" {
		return
	}
	secretEnv := deploykit.ResolveHookSecretEnv(boxName, instance, meta, credServiceVNC, pluginCredentialAccess())
	hookEnv := append(append([]string{}, cliEnv...), secretEnv...)
	if err := runHook(engine, containerName, meta.Hook.PreRemove, hookEnv); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: pre_remove hook failed: %v\n", err)
	}
}

// podMarshalNode builds the per-entry node-form marshal callback deploykit.CleanDeployEntry takes.
// It resugars each plan step via the loader-threaded Primaries snapshot (HostBuild("loader-threaded")
// — the SAME permanent D-fact leg candy/plugin-fleet/plugin-deploy-pod use), so the clean runs
// PLUGIN-SIDE without the charly-init DeployStateHost registration (#55 coneC-dsh — the
// pod-config-clean-deploy-entry host seam is DELETED). A HostBuild failure degrades to an empty
// map (a plan with no plugin-verb sugar marshals identically).
func podMarshalNode() func(name string, node *deploykit.DeployNode) (*yaml.Node, error) {
	primaries := map[string]string{}
	if cmdExec != nil {
		if out, err := cmdExec.HostBuild(cmdCtx, "loader-threaded", nil); err == nil {
			var t spec.Threaded
			if json.Unmarshal(out, &t) == nil {
				primaries = t.Primaries
			}
		}
	}
	return func(_ string, node *deploykit.DeployNode) (*yaml.Node, error) {
		return deploykit.MarshalDeployNode(node, primaries)
	}
}

// cleanDeployEntry runs deploykit.CleanDeployEntry PLUGIN-SIDE (#55 coneC-dsh — the
// pod-config-clean-deploy-entry host seam is DELETED). The reader is the cycle-free
// loaderkit.LoadHostDeployConfigViaExecutor read (loadPodDeployConfig); the marshal resugars via
// loader-threaded Primaries (podMarshalNode). Best-effort (deploykit.CleanDeployEntry swallows its
// own errors with stderr warnings) — matching the former host leg.
func cleanDeployEntry(ctx context.Context, boxName, instance string) error {
	deploykit.CleanDeployEntry(boxName, instance, podMarshalNode(), loadPodDeployConfig, ctx)
	return nil
}

// cleanDeployEntryAndReport is the whole post-removal deploy-entry step, with the cleaner injected so
// the two outcomes are testable: a successful clean reports what went with the entry, and a failed one
// reports the error instead — never the note, which would claim a removal that did not happen.
func cleanDeployEntryAndReport(ctx context.Context, boxName, instance string,
	clean func(context.Context, string, string) error, w io.Writer) {
	if err := clean(ctx, boxName, instance); err != nil {
		_, _ = fmt.Fprintf(w, "Warning: cleaning deploy entry: %v\n", err)
		return
	}
	_, _ = fmt.Fprintln(w, deployEntryDiscardNote(boxName, instance))
}

// deployEntryDiscardNote is the message printed when `remove` deletes the deploy entry. Without this
// line the removal is silent, and that entry is where the deployment's CONFIGURATION lives — the image
// tag, the publish overrides, the device set and the env. Losing them that way is what made a
// remove+re-add come back on a random port (charly#989; a derived port now comes back stable, D-PUB-3), so the operator is told what goes
// and how to keep it.
func deployEntryDiscardNote(boxName, instance string) string {
	label := boxName
	if instance != "" {
		label = boxName + "/" + instance
	}
	return fmt.Sprintf("[charly] the deploy entry for %s is gone: its configuration goes with it "+
		"(if there was one — this line prints whether or not it existed) "+
		"(image tag, published port, devices, env). Re-create it with `charly config`, or pass "+
		"--keep-deploy to keep the entry and only drop the instance.", label)
}

// deployUnitPaths is the set of unit files a deployment owns: its quadlet, its pod unit (sidecar mode),
// one .container per sidecar, and the volume lease holder unit of its container in the systemd user
// directory. Built here rather than inline so a test can assert the SET, not just
// what a caller happens to pass on — dropping the sidecar loop would otherwise be invisible.
func deployUnitPaths(qdir, svcDir, boxName, instance, podBase string, sidecarNames []string) []string {
	paths := []string{
		filepath.Join(qdir, kit.QuadletFilenameInstance(boxName, instance)),
		filepath.Join(qdir, kit.PodQuadletFilenameInstance(boxName, instance)),
		filepath.Join(svcDir, deploykit.VolumeLeaseServiceName(kit.ContainerNameInstance(boxName, instance))),
	}
	for _, sc := range sidecarNames {
		paths = append(paths, filepath.Join(qdir, podBase+"-"+sc+".container"))
	}
	return paths
}

// removeSidecarConfigs deletes the sidecar config files belonging to this deploy — unless the caller
// asked to KEEP the deploy, in which case none are touched. They are part of the deployment whose entry
// and units `--keep-deploy` preserves; deleting them leaves the same half-kept deploy the unit guard
// exists to prevent, one layer out (plugin-pod#18). Kept as a function so the decision is testable
// against real files rather than only by reading the call site.
func removeSidecarConfigs(keepDeploy bool, scDir, podBase string, sidecarNames []string, w io.Writer) error {
	if keepDeploy {
		return nil
	}
	entries, err := os.ReadDir(scDir)
	if err != nil {
		return nil // no sidecar config dir is a deployment without sidecar configs
	}
	for _, sc := range sidecarNames {
		scfPrefix := podBase + "-" + sc + "-"
		for _, entry := range entries {
			if !strings.HasPrefix(entry.Name(), scfPrefix) {
				continue
			}
			scfPath := filepath.Join(scDir, entry.Name())
			if err := os.Remove(scfPath); err != nil {
				if os.IsNotExist(err) {
					continue
				}
				return fmt.Errorf("removing sidecar config %s: %w", scfPath, err)
			}
			_, _ = fmt.Fprintf(w, "Removed %s\n", scfPath)
		}
	}
	return nil
}

// removeUnitFiles deletes the deployment's unit files — unless the caller asked to KEEP the deploy, in
// which case none are touched. The units (quadlet, pod, and every sidecar .container) are part of the
// deployment whose entry `--keep-deploy` preserves; deleting any of them leaves a half-kept deploy that
// `charly start` cannot resume, which is exactly the failure plugin-pod#18 is about. Kept as its own
// function so the decision is testable against real files instead of only by reading the call site.
func removeUnitFiles(keepDeploy bool, paths []string, w io.Writer) error {
	if keepDeploy {
		// Report only what is actually there: announcing "Kept <path>" for a unit that does not exist
		// is the mirror of announcing a removal that never happened — the exact defect this file just
		// stopped doing on the discard path.
		for _, p := range paths {
			if _, err := os.Stat(p); err != nil {
				continue
			}
			_, _ = fmt.Fprintf(w, "Kept %s (--keep-deploy)\n", p)
		}
		return nil
	}
	for _, p := range paths {
		if err := os.Remove(p); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return fmt.Errorf("removing %s: %w", p, err)
		}
		_, _ = fmt.Fprintf(w, "Removed %s\n", p)
	}
	return nil
}

// runPodRemove is the full `charly remove` orchestration, ported verbatim from the former
// charly/commands.go podRemoveCmd.Run() (minus tunnel-stop, already handled by the caller, and
// minus the arbiter-release bracket, which the caller defers to the host seam).
// Injected so the teardown cleanup is unit-testable without an engine, the same seam
// discipline containerExists/removeContainer use for the container reap.
var (
	listProvisionedSecretNames = deploykit.ListProvisionedSecretNames
	removePodmanSecrets        = deploykit.RemovePodmanSecrets
)

func runPodRemove(box, instance string, purge, keepDeploy bool, cliEnv []string, rt *kit.ResolvedRuntime, sel podSelection) error {
	boxName := kit.ResolveBoxName(box)

	// The engine selection is resolved ONCE by the caller (`charly remove`), which uses the same
	// selection for the tunnel read: there is no second resolution and no error for this function
	// to swallow. resolveTeardownSelection keeps ONLY the documented best-effort case (an
	// unreadable overlay must not block orphan teardown) and warns when it degrades; a readable
	// overlay is resolved strictly.
	engine := sel.binary()
	containerName := kit.ContainerNameInstance(boxName, instance)

	// Run pre_remove hooks (best-effort, before stopping)
	runPreRemoveHook(engine, containerName, boxName, instance, cliEnv)

	if rt.RunMode == "quadlet" {
		svc := kit.ServiceNameInstance(boxName, instance)
		// Sidecar names are needed BEFORE any file is deleted: their services have to be stopped
		// while their units still exist, and their containers reaped before the quadlets go away.
		sidecarNames := resolveSidecarNames(boxName, instance)
		podBase := kit.PodNameInstance(boxName, instance)

		// Stop the sidecars first, then the main service. A sidecar's unit is generated from its
		// .container file, so stopping it after that file is deleted (and the daemon reloaded) is
		// no longer possible — its container would simply be left running.
		for _, sc := range sidecarNames {
			_ = exec.Command("systemctl", "--user", "stop", podBase+"-"+sc+".service").Run()
		}
		stop := exec.Command("systemctl", "--user", "stop", svc)
		_ = stop.Run()

		// Confirm the containers are actually GONE before the quadlet files are deleted.
		//
		// The systemctl stop above is best-effort by design, but its outcome is load-bearing: it
		// is the ONLY thing that reaps the container in quadlet mode (unlike the direct-mode
		// branch below, which explicitly stops and removes). If it does not — a unit stuck in
		// failed/activating, an ExecStop that hits its stop timeout, a unit systemd no longer
		// knows about — the container survives; and once the quadlet file is deleted and the
		// daemon reloaded, the unit ceases to exist and NOTHING will ever tear that container
		// down again. It is then orphaned permanently, holding its netns and, with it, its
		// aardvark-dns registration — which is how a stale DNS entry outlives the deploy that
		// created it and breaks container-name resolution host-wide.
		//
		// Verify-then-remove, so a container systemd already reaped costs one cheap existence
		// check and nothing else.
		names := append([]string{containerName}, sidecarContainerNames(podBase, sidecarNames)...)
		ensureContainersRemoved(engine, names)

		qdir, err := kit.QuadletDir()
		if err != nil {
			return err
		}

		// With --keep-deploy the deploy entry AND its unit stay put, so `charly start` can bring the
		// same deployment back on the SAME published port. Removing the unit while keeping the entry
		// was the worst of both: `start` then fails with "resolve plan: not configured" and the only
		// recovery is `charly config`, which allocates a NEW random port (plugin-pod#18).
		unitDir, err := kit.SystemdUserDir()
		if err != nil {
			return err
		}
		unitPaths := deployUnitPaths(qdir, unitDir, boxName, instance, podBase, sidecarNames)
		if err := removeUnitFiles(keepDeploy, unitPaths, os.Stderr); err != nil {
			return err
		}

		// Remove sidecar config files. Naming convention is `<podBase>-<sidecar>-<purpose>.<ext>`
		// (e.g. charly-foo-tailscale-serve.json). The prefix is anchored to the sidecar NAME so
		// unrelated sidecars/bases can't match.
		// --keep-deploy keeps the sidecar CONFIG files too: they are part of the deployment whose
		// entry and units we just preserved. Deleting them leaves the same half-kept deploy the unit
		// guard exists to prevent, one layer further down (plugin-pod#18).
		if scDir, scErr := kit.SidecarConfigDir(); scErr == nil {
			if err := removeSidecarConfigs(keepDeploy, scDir, podBase, sidecarNames, os.Stderr); err != nil {
				return err
			}
		}

		// Stop companion services before removing (best-effort)
		stopTunnel := exec.Command("systemctl", "--user", "stop", deploykit.TunnelServiceFilename(boxName))
		_ = stopTunnel.Run()
		stopEnc := exec.Command("systemctl", "--user", "stop", deploykit.EncServiceFilename(boxName))
		_ = stopEnc.Run()

		svcDir, svcDirErr := kit.SystemdUserDir()
		if svcDirErr == nil {
			tunnelPath := filepath.Join(svcDir, deploykit.TunnelServiceFilename(boxName))
			if err := os.Remove(tunnelPath); err == nil {
				fmt.Fprintf(os.Stderr, "Removed %s\n", tunnelPath)
			}
			encPath := filepath.Join(svcDir, deploykit.EncServiceFilename(boxName))
			if err := os.Remove(encPath); err == nil {
				fmt.Fprintf(os.Stderr, "Removed %s\n", encPath)
			}
		}

		cmd := exec.Command("systemctl", "--user", "daemon-reload")
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("systemctl daemon-reload failed: %w\n%s", err, strings.TrimSpace(string(output)))
		}
		fmt.Fprintf(os.Stderr, "Reloaded systemd user daemon\n")

		// Clear any lingering failed state for main + companion services (best-effort)
		for _, unit := range []string{
			svc,
			deploykit.TunnelServiceFilename(boxName),
			deploykit.EncServiceFilename(boxName),
		} {
			rf := exec.Command("systemctl", "--user", "reset-failed", unit)
			_ = rf.Run()
		}

		// The containers are gone and the deploy entry that names the volumes is still there.
		if err := releaseRemovedDeployment(boxName, instance); err != nil {
			return err
		}
		if !keepDeploy {
			if err := removeInnerVolumeStorage(engine, boxName, instance); err != nil {
				return err
			}
		}
		if purge {
			purgeDeployArtifacts(engine, boxName, instance)
		}
		if !keepDeploy {
			removeProvisionedSecrets(engine, boxName, instance)
			cleanDeployEntryAndReport(cmdCtx, boxName, instance, cleanDeployEntry, os.Stderr)
		}
		return nil
	}

	// Direct mode: stop + rm
	name := kit.ContainerNameInstance(boxName, instance)

	stop := exec.Command(engine, "stop", name)
	_ = stop.Run()

	rm := exec.Command(engine, "rm", name)
	_ = rm.Run()

	fmt.Fprintf(os.Stderr, "Removed container %s\n", name)

	if err := releaseRemovedDeployment(boxName, instance); err != nil {
		return err
	}
	if !keepDeploy {
		if err := removeInnerVolumeStorage(engine, boxName, instance); err != nil {
			return err
		}
	}
	if purge {
		purgeDeployArtifacts(engine, boxName, instance)
	}
	if !keepDeploy {
		removeProvisionedSecrets(engine, boxName, instance)
		cleanDeployEntryAndReport(cmdCtx, boxName, instance, cleanDeployEntry, os.Stderr)
	}
	return nil
}
