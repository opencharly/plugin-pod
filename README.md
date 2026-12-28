# plugin-pod

The kind `pod`: a container that runs a box, with its own storage and its published endpoints.

## What it provides

- `kind:pod` — one node for one container. The node makes the container; it never describes one that another tool has
  made.

A box is the recipe of an image, and a source is an image that somebody else has made. `description` and `from` are
required. A virtual machine, the kind `vm`, has the same fields:

| Field | What it says | Without it |
|---|---|---|
| `from` | the box or the source that runs. Or another pod or virtual machine, to get a second one like it | an error |
| `publish` | which endpoints of the box this host can reach, and at which port: `publish: {http: {port: 8080}}`. Without `port`, charly chooses one and keeps it | this host reaches none |
| `mount` | where the data of a directory is kept. `mount: {orders: {name: shop-data}}` keeps `orders` in the volume node `shop-data`, which is written in the same `charly.yml` | each directory that the box declares gets a volume that only this pod has |
| `placement` | where a cluster runs the pod, for a pod that is written inside a `kubernetes` node | the cluster decides |
| `config` | settings that only the program running the pod understands | none |

**The pod does not name the program that runs it.** That is chosen for the whole machine, in its own document (`driver:`),
and is `podman` unless that document says otherwise.

**A second pod like the first** has its own data. Only a volume that the first one mounts with `name:` is used by both.

**Other nodes can be written inside a pod:** `pod`, `vm`, `local`, `kubernetes` and `agent`, which run in it, and `volume`.
`charly deploy del` removes all of them with the pod, and the data in those volumes too. A volume at the top of
`charly.yml` stays.

## Use it

This `charly.yml` is complete:

```yaml
repo: example/demo                  # the GitHub owner and name of your repository

shop:
  pod:
    description: The shop.
    from: shop-box

shop-copy: {pod: {from: shop}}      # a second one, with orders of its own

shop-box:                           # the box both run
  description: A box that says hello.
  from: debian-image
  mount: {orders: {path: /orders}}  # kept when a pod is stopped or deployed again
  file: {/hello: {content: "hello"}}
  entrypoint: [sh, -c, 'cat /hello; trap "exit 0" TERM; sleep infinity & wait']

# What the box starts from, and the operating system it holds.
debian-image: {source: {description: The Debian base image., oci: 'docker.io/library/debian:13-slim', os: debian}}
debian:
  os:
    description: Debian 13.
    family: debian
    inherit: [linux]
    package_manager: apt
    init: {container: supervisord, system: systemd}
supervisord: {init: {description: Runs services in a container., format: supervisord}}
systemd: {init: {description: Runs services on a booted system., format: systemd}}
```

Run `charly box validate` in the directory of that `charly.yml`. It ends with exit code 0, or names the file, the line
and the mistake.

Full reference: https://opencharly.ai/reference/plugin/github-com-opencharly-plugin-pod/plugin-pod/

## OpenCharly

**The hive coding tool for you and your agents.**

- Documentation: https://opencharly.ai
- Development happens in the [opencharly/opencharly](https://github.com/opencharly/opencharly) umbrella: its README is the development setup, its `AGENTS.md` is the rulebook.
- Issues: file them in this repository, through the org issue form.
