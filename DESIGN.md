# DESIGN.md — plugin-pod: the word `pod`

The umbrella `DESIGN.md` holds the laws and the rules general to every word. This file holds the design of
the word `pod`, which this repository serves. Its rules have ids of their own, `D-POD-<n>`, and cite the
umbrella's ids where a general rule answers too.

**D-POD-1 A pod is written where it is created, with the fields of a virtual machine.** A `pod` node has
`from:`, `publish:`, `mount:`, `placement:` and `config:` — the same fields, inner nodes and captures a `vm`
has — and it holds or stands beside other nodes as its kind row says (`schema/pod.cue`). A pattern that
works on one and not the other is a defect in the plugins, never a documented limitation; what differs
between them is driver data and the os boot content. A pod that is a guest of a cluster states its own
`placement:`; the cluster's `default:` applies where it names none. Inside another node a pod needs what a
container engine needs there: `device` fused and tun, and user-namespace isolation.

**D-POD-2 A pod whose `from:` names another pod is an instance of it.** The source's body is its origin
step of the defaults chain, inner and beside nodes included; the values bound to an identity are the
instance's own — a pinned published port, the implicit volume nodes, and every name derived from its
identity.

**D-POD-3 `publish` and `mount` belong to `pod` and `vm`.** A `default:` may supply them for a node; it
never carries a second meaning.

**D-POD-4 A pod gets nothing from its host without a `need` or `use`, and then the least that satisfies
it.** Detection only answers whether the host can grant one.

**D-POD-5 A pod carries no raw runtime setting** — no capability list, security option or device path. A
grant that no host capability type expresses is a new type by its plugin. The one exception is `config:`,
the value a bound driver's plugin understands: that plugin defines its fields, and the value never names a
driver, never repeats a grant or a size, and holds none of those raw settings. Core validates `config:`
before anything is realized, not at authoring time, because the document
names no driver; a bound driver whose plugin defines no such schema is an error naming it. What differs
from system to system is a value (D-VALUE-9); what the nearest value answers counts (D-VALUE-3).

**D-POD-6 A `publish` entry names an endpoint the pod's stack provides and carries a port and an address.**
The port is a number or `auto`; the address is `127.0.0.1` unless written. No two endpoints of one stack
have the same address, and the error names both. Endpoints that share a guest port and transport share one
publication: published to the same host port they are that one, and to two different host ports they are an
error naming both.

**D-POD-7 A published entry without a port derives one from the pod's identity**, within `port_range`,
stable across realizations and recorded in the state; `auto` leases any free port of the range at each
realization and never one another node's pinned or derived port. `port_range` is `40000`–`49999` unless the
machine's document sets one.

**D-POD-8 A pod's `mount:` maps a declared mount point, or a name with its own `path`, to a volume.** The
volume the entry's `name` references is the volume node so named, looked up in the call; a name without a
dot that names no node yet is the top-level volume written for it; otherwise the volume is an implicit
inner node configured by `type` and `host`. An entry with a `name` carries no `type` and no `host`. A
declared mount point the map does not name is mounted on an implicit inner node. An entry whose key names
no declared mount point states its `path`. A mount
without a `name` and a volume node in the same node never share a name, and the error names the node and
the mount. In a map, the key `default` is that map's entry default, fields for every entry that does not
name them; no user name may be `default`. `publish:` covers the endpoints the composed stack provides and
`mount:` the mount points the content declares; `publish:` has no schema default because it opens a port,
while `mount:` has `{default: {}}`, so every declared mount point is mounted unless its entry is `null`.

**D-POD-9 A pod's secret reaches its programs through their input, or from a shell in the pod.** Core
puts the secret in place of its mark where an action with the mark is compared or where a program starts
whose `stdin` has it (D-SECRET-2); a program gets a secret through `stdin` or from a file, and one that
takes it only as an argument or a variable gets it from a shell in the place where it runs, which is only
done inside a box, as a pod is; a mark in a command line is an error of the plugin, found when the program
would start. An engine gives a secret as a file and not as a variable, which it would show to everybody
(D-SECRET-3).

**D-POD-10 `restore` returns a pod to a capture it took, in place and under its lock:** its filesystem and,
when the capture holds them, its processes. It is the one way back to a known state; the kind and a driver
have no second one.

## Shapes

`schema/pod.cue` holds `#PodKind`: the row of the kind `pod`, what it creates, admits and stands beside, and
the host need of a pod inside another node. The authored fields are the contract's `schema.#MachineFields`.
