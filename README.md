<p align="center">
  <a href="" rel="noopener">
 <img width=200px height=100px src="./ktunnel-logo/cover.png" alt="Ktunnel logo"></a>
</p>

<h3 align="center">ktunnel</h3>
<h4 align="center">A CLI tool that establishes a reverse tunnel between a kubernetes cluster and your local machine</h3>

<div align="center">

  [![Status](https://img.shields.io/badge/status-active-success.svg)]() 
  [![GitHub Issues](https://img.shields.io/github/issues/omrikiei/ktunnel.svg)](https://github.com/omrikiei/ktunnel/issues)
  [![GitHub Pull Requests](https://img.shields.io/github/issues-pr/omrikiei/ktunnel.svg)](https://github.com/omrikiei/ktunnel/pulls)
  [![License: GPL v3](https://img.shields.io/badge/License-GPLv3-blue.svg)](https://www.gnu.org/licenses/gpl-3.0)

</div>

---

<p align="center">Expose your local resources to kubernetes
    <br> 
</p>

## 📝 Table of Contents
- [Installation](#installation)
- [About](#about)
- [Usage](#usage)
- [Security model](./docs/security.md)
- [Documentation](./docs/index.md)
- [Roadmap](./ROADMAP.md)
- [Authors](https://github.com/omrikiei/ktunnel/contributors)

## 🏁 Installation <a name = "installation"></a>
| Distribution                                        | Command / Link                                                                          |
|-----------------------------------------------------|-----------------------------------------------------------------------------------------|
| Pre-built binaries for macOS, Linux, and Windows    | [GitHub releases](https://github.com/omrikiei/ktunnel/releases)                         |
| Homebrew  (macOS and Linux)                         | `brew tap omrikiei/ktunnel && brew install omrikiei/ktunnel/ktunnel`                                     |
| [Krew](https://krew.sigs.k8s.io/)                   | `kubectl krew install tunnel`                                                           |

### Building from source

Clone the project
```
git clone https://github.com/omrikiei/ktunnel; cd ktunnel
```
Build the binary
```
CGO_ENABLED=0 go build -ldflags="-s -w"
```
You can them move it to your bin path
```
sudo mv ./ktunnel /usr/local/bin/ktunnel
```
Test the command
```
ktunnel -h
```

## 🧐 About <a name = "about"></a>
Ktunnel is a CLI tool that establishes a reverse tunnel between a kubernetes cluster and your local machine.
It lets you expose your machine as a service in the cluster or expose it to a specific deployment. 
You can also use the client and server without the orchestration part.
*Although ktunnel is identified with kubernetes, it can also be used as a reverse tunnel on any other remote system*

Ktunnel was born out of the need to access my development host when running applications on kubernetes. 
The aim of this project is to be a holistic solution to this specific problem (accessing the local machine from a kubernetes pod).
If you found this tool to be helpful on other scenarios, or have any suggesstions for new features - I would love to get in touch.

<p align="center">
<img src="./docs/request_sequence.png" alt="Ktunnel schema">
</p>

<p align="center">
<img src="./docs/ktunnel diagram.png" alt="Ktunnel schema">
</p>

## 🎈 Usage <a name="usage"></a>
### Expose your local machine as a service in the cluster
This will allow pods in the cluster to access your local web app (listening on port 8000) via 
http (i.e kubernetes applications can send requests to myapp:80)
```bash
ktunnel expose myapp 80:8000
ktunnel expose myapp 80:8000 -r # use an existing deployment & service as they are, or create them
```

`--reuse` adopts. If the Deployment and Service are already there — because you
wrote them yourself for a private registry or a security context your cluster
admits — ktunnel uses them exactly as they stand and does not modify them, and
does not delete them on exit either. If they are not there, it creates them, and
removes what it created when you stop it. `--force` deletes and recreates
instead.

### Inject to an existing deployment
This opens a listening port inside the deployment's own pods, tunnelled to your
local machine, so the application reaches your laptop at `localhost:3306`.
```bash
ktunnel inject deployment mydeployment 3306
```

The sidecar's listeners are pod-local: only containers in an injected pod reach
your machine through them. So every replica is injected and every replica is
tunnelled — forwarding to one arbitrary pod of several would leave the rest with
the port closed, and nothing to say which pod was the working one. A deployment
with three replicas takes three local ports, counting up from `--port`, and
opens three streams to your machine.

Replicas added while the tunnel is up are picked up the next time it is rebuilt,
since the set of pods is resolved once per connection attempt.

### Inject to an existing statefulset
Same thing for an application that is a StatefulSet rather than a Deployment —
a PHP app with xdebug, say, which is where this was asked for:
```bash
ktunnel inject statefulset owl-app 9003
```

Every ordinal is injected and every ordinal is tunnelled, and local ports are
handed out in ordinal order: with `--port 28688`, `owl-app-0` is on 28688,
`owl-app-1` on 28689, and it stays that way across reconnects. A StatefulSet's
pods are identities rather than interchangeable replicas, so the port a pod is
reached on has to keep meaning that pod.

A StatefulSet whose `updateStrategy` is `OnDelete` does not restart its pods
when its template changes. ktunnel says so before it patches anything, and then
waits for you to delete them.


### Print the manifests instead of applying them
`--print-manifests` writes the Deployment and Service ktunnel would create, as
YAML, and exits without contacting the cluster — useful for checking them into
a repo, adapting them for a private registry, or applying them yourself:

```bash
ktunnel expose myapp 80:8000 --print-manifests > ktunnel.yaml
ktunnel expose myapp 80:8000 --print-manifests | kubectl apply -f -
```

The manifests come from the same code the command runs, so they cannot drift
from what `ktunnel expose` actually creates. Everything else goes to stderr, so
the pipe stays clean.

### Which namespace
`--namespace` if you pass it; otherwise the namespace of your kubeconfig
context (`--context` selects which context); otherwise `default`. It is
resolved once, at startup, and printed with its source, so there is no guessing
which namespace the objects went to:

```
Using namespace team-a (kubeconfig context "dev")
```

### What it will do, before it does it
Both commands print their plan before the first write, and say what happens
when you stop them:

```
In namespace team-a, ktunnel will:
  use the existing deployment team-a/myapp as it is (2 replica(s), image nexus.corp.example/ktunnel:v2.1.0); it will be neither modified nor deleted
  create service team-a/myapp (ClusterIP, port(s) 80->8080)
On exit it will remove service myapp, and leave deployment myapp as it was.
```

`inject` says the same about the container it adds, how many pods that
restarts, and which local ports the replicas take.

### Reconnecting
`expose`, `inject` and `client` reconnect on their own when a tunnel drops -- a
dropped VPN, a suspended laptop, a rescheduled pod. Each attempt rebuilds the
whole local side: it re-resolves the tunnel server's pod, rebuilds the
port-forward and reopens the stream, with an exponential backoff from 1s up to
30s that resets once a tunnel has stayed up for a minute.

**Open connections do not survive a reconnect.** The cluster-side listener is
closed and every connection through it is dropped, exactly as any TCP proxy
restart does; a fresh listener binds the same port when the tunnel comes back.

Cluster resources are never recreated by a reconnect. If the deployment is
deleted mid-session, ktunnel keeps retrying and says why, rather than quietly
recreating what you removed.

The default is to retry forever, which is what an interactive session wants.
Under a process supervisor, ask for an exit code instead:

```bash
# exit non-zero the moment the tunnel drops, and let systemd restart it
ktunnel expose myapp 80:8000 --exit-on-disconnect

# or give up after 10 consecutive failed attempts
ktunnel expose myapp 80:8000 --max-reconnect-attempts 10
```

ktunnel exits 0 on Ctrl+C and 1 when it gives up.

### Shell completion
`ktunnel completion <bash|zsh|fish|powershell>` prints the completion script
for your shell; `ktunnel completion zsh --help` shows where to put it.

Completion knows about the cluster, not just the command names: `--context`
completes from your kubeconfig, `--namespace` from the namespaces you can
list, and the object name completes from the workloads that exist.

```bash
# zsh, for the current shell
source <(ktunnel completion zsh)

ktunnel inject statefulset <TAB>          # the statefulsets in the namespace
ktunnel inject deployment -n other <TAB>  # ...in that one instead
```

A cluster that is unreachable, or credentials that may not list namespaces,
complete to nothing rather than printing an error over your command line.

### Resource Cleanup
ktunnel now automatically tracks and cleans up resources (deployments and services) when the process exits. This ensures no orphaned resources are left in your cluster, even after unexpected shutdowns.

- Resources are automatically cleaned up when you press Ctrl+C
- A 30-second timeout ensures cleanup doesn't hang indefinitely
- Use the `-v` flag for verbose logging to see cleanup operations
```bash
ktunnel expose myapp 80:8000 -v
```

### Security
Since **v2.4** the tunnel is authenticated, with no flags to remember. Every
run mints a bearer token, and `expose` also mints a throwaway CA and server
certificate, ships them to the tunnel server as a Secret, and keeps its own
half in memory — so `expose` is encrypted by default. `--tls` is accepted and
does nothing now that it asks for what already happens; `--insecure` turns both
encryption and authentication off. `inject` is token-only by design: it patches
a workload ktunnel does not own, so eject stays one container in, one container
out, and the sidecar's listeners are pod-local anyway. A `--image` pinned to a
pre-v2.4 server serves plaintext — ktunnel logs the cause and the flag once and
continues unencrypted — and a namespace that forbids `secrets: create` keeps
the token and drops TLS, saying so before it starts.

What that does not buy: **anyone who can reach a tunnelled port still reaches
whatever is listening behind it on your machine.** The token guards the tunnel,
not the ports the tunnel opens. That is the trade for a tool that installs no
operator and needs no cluster-wide permissions, and it makes ktunnel a
development-cluster tool.

[docs/security.md](./docs/security.md) has the whole picture: what is reachable
from where, what is encrypted, what authenticates what, the Kubernetes
permissions ktunnel uses, and how to narrow the exposure.

### Star History

[![Star History Chart](https://api.star-history.com/svg?repos=omrikiei/ktunnel&type=Timeline)](https://star-history.com/#omrikiei/ktunnel&Timeline)

Made with ❤️ in [Gedera](https://en.wikipedia.org/wiki/Gedera)!
