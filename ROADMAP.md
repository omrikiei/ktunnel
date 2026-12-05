# ktunnel roadmap

ktunnel opens a reverse tunnel from a Kubernetes cluster to your machine, so
a Service in the cluster resolves to code running on your laptop. It is a
single static binary, it installs no operator, it defines no CRDs, and it
needs no cluster-wide permissions. That is the whole pitch, and everything
below is ordered to protect it.

## How to read this

Every item is a task. Tick it when it lands; a release is done when its list
is. Each carries its effort and its issues:

- **S** ≈ a focused change · **M** ≈ a change with a design decision in it ·
  **L** ≈ needs its own design document

Releases are ordered by four questions, applied in order:

1. **Does the tool do what it says?** A command that cannot work is worse
   than a missing feature, because it costs the user a debugging session
   before they find out.
2. **Is it predictable?** Resources it creates, adopts and deletes should be
   obvious before and after the fact.
3. **Is it safe?** Ordered third deliberately — see the note in v2.4.
4. **Does it reach far enough?** More workload kinds and more platforms.

---

## v2.1 — Reliability · **shipped**

The tunnel survives losing its connection: closed laptop, dropped VPN,
rescheduled tunnel-server pod.

- [x] Reconnect with exponential backoff and jitter, rebuilding the whole
      local side each attempt — **L** · #114
- [x] `--exit-on-disconnect` and `--max-reconnect-attempts`, for process
      supervisors — **S** · #133
- [x] gRPC keepalive on the client, so a half-open connection is noticed at
      all — **S**
- [x] `--tls` turns TLS on — it never did, on any release — **S** · #114
- [x] The server stops when its context is cancelled, instead of carrying
      traffic on every tunnel already open — **M**
- [x] Neither side leaks a goroutine and a socket per session per
      reconnect — **M**
- [x] A failed port-forward no longer leaks two goroutines per attempt,
      unbounded — **S**

---

## v2.2 — `inject` actually works · **shipped**

**Why first:** `inject` is one of ktunnel's two headline commands, and it
could not forward to any Deployment that did not already carry the two
labels `expose` sets on the Deployments it creates. The sidecar injected,
the pod reported `2/2 Running`, and the port-forward retried `found 0
running pod(s)` forever. Not a regression — it predated the v2.x work, so
half the product had been broken for years.

- [x] Resolve pods from the Deployment's own `spec.selector` instead of
      ktunnel's labels — **S** · #171, #115
- [x] Refuse a Deployment whose selector is absent or empty, by name, rather
      than matching every pod in the namespace — **S**
- [x] Skip pods that are terminating: `Phase: Running` for the whole grace
      period, and the newest match until a replacement exists — **S**
- [x] Rollout-window test: the selector matches old and new pods at once —
      **S** · #171
- [x] Decide and document multi-replica `inject` semantics — **M** · #96
      <br>Decided: every replica is injected and tunnelled. The sidecar's
      listeners are pod-local, so one arbitrary pod of N leaves N-1 pods
      with the port closed and nothing to say which one works.
- [x] Document the threat model, ahead of the fix in v2.4 — **S** · #80
      <br>[docs/security.md](docs/security.md). Writing down "the tunnel is
      unauthenticated; anyone who can reach the Service can reach your
      laptop" cost an afternoon. The fix is expensive; the warning was not.

---

## v2.3 — Predictable resources · **shipped**

**Why it was second:** this is the single largest cluster of user complaints,
and #134 is worth reading in full — one user listing everything confusing
about the tool at once. Half of its list was already fixed in v2.0–v2.1; the
rest of it was resource lifecycle and messaging, and is now done.

- [x] `--reuse` genuinely reuses, instead of merge-patching ktunnel's own
      template over the Deployment it was pointed at — **M** · #120, #94
- [x] `--reuse` removes what the run created and leaves what it adopted;
      teardown keyed off the flag rather than off what happened — **S** · #120
- [x] Errors on the `expose` path name the object and the way out, including
      a `Get` failure that is not "not found" — **S** · #134
- [x] Say what will be created, adopted and deleted **before** doing it —
      **S** · #134
      <br>Both commands decide the whole plan before the first write and
      print it, ending with what stays and what goes on exit. `expose` no
      longer creates the Deployment before discovering it must refuse over
      the Service.
- [x] Namespace precedence: flag vs. kubeconfig context, resolved once and
      reported — **S** · #134
      <br>`--namespace` defaulted to the literal `default`, so the flag was
      always set and the context's namespace was never read. Behaviour
      change: a context with a namespace now wins over nothing at all.
- [x] Errors naming the object and the fix on the `inject` and forwarding
      paths — **M** · #134
      <br>Every API failure names the object as `deployment ns/name` and,
      where the class of failure has one, the way out: missing points at
      `--namespace`/`--context`, forbidden at the RBAC in
      `docs/security.md`, a bind failure at `--port`.
- [x] `--print-manifests`: emit the Deployment and Service to apply
      yourself — **M** · #94, #120
      <br>Reprioritised down: both issues wanted this because they were
      fighting `-r` to adopt a hand-written Deployment, and `-r` adopts
      properly now. What remains is the convenience of not writing the
      manifest from scratch — still worth having, no longer load-bearing.

---

## v2.4 — Secure by default · **shipped**

**Why third, not first.** The in-cluster tunnel server was unauthenticated:
anything in the cluster that could reach its Service could open a tunnel to
your machine. That was the most serious design gap ktunnel had, and it was
ordered below broken commands and confusing resources for two reasons —
ktunnel is used against development clusters by the person who owns both ends,
and the fix was the largest piece of work on this page. Ordered third, not
ignored: v2.2 shipped the honest warning while this was built.

The design is in
[docs/plans/2026-08-31-v2.4-secure-by-default-design.md](docs/plans/2026-08-31-v2.4-secure-by-default-design.md).

- [x] Per-session credentials: generate a CA and server certificate, ship
      them as a Secret, mount into the server pod — **L** · #166
      <br>`pkg/creds` mints a CA, a leaf for `localhost`/`127.0.0.1`/the
      service DNS name, and a token, all in memory — a `SIGKILL` leaves no
      credential material anywhere. The Secret is tracked and deleted after
      the Deployment, so credentials never disappear from under a running
      pod.
- [x] Make `--tls` real for `expose` and `inject` — today both reject it,
      because nothing mounts a certificate — **L** · #166, #70
      <br>Turned around: `expose` encrypts by **default** and `--tls` is now
      an accepted no-op, since refusing it would break the command lines
      written against the v2.3 error and honouring it would imply the
      default is weaker. `--insecure` is the way back. `inject` stays
      token-only — see below.
- [x] Bearer token shared between client and server, on by default —
      **M** · #80
      <br>gRPC metadata and a stream interceptor, so no proto change and no
      wire-format break. The check runs *before* `InitTunnel`, so a rejected
      caller cannot even make the server bind a tunnelled port.
- [x] `--cert`/`--key` reach the server as one unparsed argument —
      **S** · #166
      <br>`fmt.Sprintf("--cert %s", cert)` was one argv entry with a space in
      it. The test covering it asserted the buggy form, which is why it
      survived.
- [x] Least-privilege RBAC and a documented ServiceAccount — **S**
      <br>[docs/rbac.yaml](docs/rbac.yaml), plus `secrets` for the per-run
      credentials. Dropping that one rule is supported: the run degrades to
      authenticated-but-unencrypted and says so first.
- [x] Ingress annotation for TLS backends — **S** · #69
      <br>Generalised to `--service-annotations`. The issue asked for
      Traefik's `service.serversscheme=https` keyed off `--tls`, but `--tls`
      is a no-op now and the annotation describes the *local* service's
      protocol, not ktunnel's channel. Every controller spells it
      differently, so the flag carries whichever key yours reads.

Decided along the way:

- **`inject` is token-only, no TLS.** A volume and a volumeMount patched into
  a Deployment ktunnel does not own make eject something other than a clean
  reverse of inject, and a partial eject leaves debris in someone else's
  object. The sidecar's listeners are pod-local regardless.
- **An older `--image` degrades rather than fails.** A pinned pre-v2.4 image
  serves plaintext; ktunnel logs the cause and the flag once and continues
  unencrypted. A pinned image is a legitimate thing to have, and this is a
  development tool.
- **A namespace without `secrets: create` keeps the token and drops TLS.** A
  token in a pod spec is revocable and lasts one run; a private key there
  would be the whole channel.

---

## v2.5 — Where the pod runs · **shipped**

Split out from what was one "beyond single-replica Deployments" release.
Both items landed in the same six lines of pod spec, and neither has
anything to do with StatefulSets, so they shipped on their own rather than
waiting on #91.

- [x] OpenShift: drop the `RunAsUser` that OCP rejects — **S** · #87
      <br>The container demanded UID 1000 and OCP's SCCs assign one from a
      per-namespace range, so `expose` did not work there at all. The
      non-root guarantee moves to the image's `USER 1000`, which is what
      the original change was reaching for. `Drop: ALL` and no privilege
      escalation come along, both required by `restricted-v2`.
- [x] Tunnel server can bind privileged ports (<1024) — **S** · #164
      <br>A pod-level `net.ipv4.ip_unprivileged_port_start` sysctl, set
      only when a port needs it. `NET_BIND_SERVICE` is the obvious grant
      and is **inert** for a non-root container — measured, with the
      capability absent from every set and the bind still refused.
      Awaiting confirmation from the reporter on a real cluster; see the
      note below.
- [x] Integration tests against a real kubelet — **M**
      <br>Prompted by v2.4.0, which shipped a crash loop past a fully
      green suite because every assertion asked about the shape of a
      manifest rather than whether the process could open the file.

**Unverified on a real target.** #164's fix is confirmed in mechanism but
not end-to-end: kind defaults every pod to `ip_unprivileged_port_start=0`
and pods do not inherit the node's value, so a privileged port binds there
whether or not ktunnel sets the sysctl. Only the unit test catches that
regression. Confirmation needs a cluster whose default is the kernel's
1024.

---

## v2.6 — Beyond single-replica Deployments · ship what's done

**Why this is the whole release.** The StatefulSet work landed on
2026-09-01 and shell completion on 2026-09-19, and neither has shipped:
master's CI has been red since the StatefulSet commit, on two jobs. A
feature on an unreleased branch behind a failing suite does nothing for
anyone. Nothing new goes into v2.6 — it ships when the suite is green.

- [x] `ktunnel inject statefulset` — **M** · #91
      <br>Same injection into a pod template a different controller owns.
      Local ports are assigned in ordinal order, so 28688 reaches `NAME-0`
      across reconnects, and an `OnDelete` update strategy is reported
      before anything is patched.
- [x] Shell completion, including object names from the cluster — **S** ·
      #76 (see Continuous)
- [x] Integration (kind): `TestInjectStatefulSetTunnelsEveryOrdinal` and
      `TestInjectStatefulSetEjectsCleanly` fail on master — **M**
      <br>Two races, and the same commit passed on the next CI run. The
      second was a real bug: `inject` and eject read the workload and wrote
      it back with no retry, so the controller writing status in between
      failed the run with a Conflict. That happens to anyone who runs
      `kubectl apply` and then `ktunnel inject`, and to eject on any Ctrl+C
      mid-rollout, where it left the sidecar behind. Both now re-read and
      re-apply on a Conflict, bounded. The first was the test probing the
      tunnelled port before the client had asked the sidecar to bind it.
- [x] Windows: `TestRunServer_StopsWhenItsContextIsCancelled` fails — **S**
      <br>The test, not the server: the "data after stop" was the close
      report for the connection the test's own readiness check had made.
- [ ] Merge the grpc 1.83.1 bump — **S** · #176
- [ ] Tag v2.6.0; close #76 and #91 against it — **S**

---

## v2.6.1 — Releases that say what they are

Small, and each one is the tool reporting something untrue about itself.

- [ ] The container image reports the literal in `cmd/root.go`, not the
      tag it was built from — every prerelease and every `edge` image
      misreports its version, which is the one thing you check when
      diagnosing a client/server mismatch. Stamp it through a `VERSION`
      build arg, default `dev`, and correct RELEASING.md's claim that the
      literal is only used by local builds — **S** · #174
- [ ] Reject `--scheme udp` instead of tunnelling TCP under that name — the
      validation in `pkg/client` is inverted (`ok != false`), so every
      lowercase scheme is accepted and the proto's own names are refused.
      See *Not planned* for why rejecting is the fix — **S**
- [ ] `freePort` in the client tests races: it closes its listener before
      returning the port, so a parallel test can claim it and the suite
      fails with `address already in use` — **S**

---

## v2.7 — Windows

- [ ] Windows behaviour regressed somewhere around 1.5 — needs a
      reproduction first — **M** · #121
      <br>Not the Windows CI failure, which looked like one and is not: the
      server stopped correctly, and the test read a message its own
      readiness probe had caused. What CI on Windows does give #121 is a
      place to put a reproduction once there is one. The reporter's
      last word (2024) was hangs on "waiting for deployment" and Ctrl+C,
      both fixed in v2.0.2 — the next step is asking whether v2.6 still
      does it.

---

## v2.8 — See what is running

ktunnel creates objects in someone's cluster and then holds a terminal.
Once more than one is open, the only way to tell what is tunnelled where
is `kubectl` and a good memory.

- [ ] `ktunnel status`: what is running in this namespace and what is
      tunnelled — **M**
- [ ] Config file for repeated setups — **M**
- [ ] Codespaces / remote-dev-container guidance — **S** · #81

---

## Continuous

Not tied to a release; pick up whenever.

- [x] Shell completion — Cobra provides it almost free — **S** · #76
      <br>Cobra's half was indeed free. The half that was not: `--context`
      completes from the kubeconfig, `--namespace` from the cluster, and
      `inject deployment`/`inject statefulset` complete the object name
      with that kind in the resolved namespace. Every cluster read is
      bounded by three seconds and every failure completes to nothing —
      a completion's stdout is the suggestion list and its stderr lands in
      the middle of the user's command line, so it has nowhere to
      complain.
- [x] `--server-memory-limit` help text said "CPU Limit in mega-bytes" — **S**
- [ ] Automated coverage for the pod-rename reconnect path, manual today — **S**
- [ ] Deprecated wrappers for the `pkg/k8s` signatures v2.4.0 changed, if
      anyone imports ktunnel as a library — **S**
- [ ] Confirm #164 on a cluster whose `ip_unprivileged_port_start` is the
      kernel's 1024 — EKS or GKE, not kind — **S** · #164
- [ ] Integration waits should end when ktunnel does: on 2026-09-01
      `inject` exited fatally in its first second and `awaitSidecar` went
      on polling for the full five minutes — **S**
- [ ] Fold what is left of TODO.md into this page and delete it — it
      predates v2.0 and still lists autocompletion as open — **S**

---

## Issues to verify and close

All verified and closed: #96, #171, #115, #120, #94 and #123 against v2.2.0,
#118 against v2.3.0, and #166, #80, #70 and #69 against v2.4.0.

Sweep of 2026-12-05 — no new issues since the 2026-08-31 sweep; these are
the open ones the releases since have answered:

- [ ] **#134** — the catalogue of everything confusing about the tool. A
      second user, who hit the first failure in it on kind, reports v2.5.0
      "working reliably". Close against v2.5.0.
- [ ] **#87** — OpenShift rejects `RunAsUser`: fixed in v2.5.0, unconfirmed
      on OCP. Close with a pointer to v2.5.0; reopen on a report.
- [x] **#76** — completion: closed by the commit that landed it.
- [ ] **#42** — web UI: decided under *Not planned*. Close as won't-fix.
- [ ] **PR #133** — exit when every tunnel closes: superseded by
      `--exit-on-disconnect` in v2.1, and conflicting. Close with thanks.

- [x] **#118** — custom requests/limits: the four `--server-cpu-*` /
      `--server-memory-*` flags exist. The second half of the report, values
      rendered as `500e-3` and `1e9`, is fixed in v2.3.0.
- [x] **#123** — pods picked by name prefix, so `react1` matched `react11`:
      pod lookup is an exact label match now, not a prefix.
- [x] **#166** — no certificate provisioning for the in-cluster server:
      every run generates a CA, a server certificate and a token and ships
      them as a Secret. Fixed in v2.4.0.
- [x] **#70** — `--ca-file` ignored: it genuinely was. Fixed for standalone
      client/server in v2.1, and for `expose` and `inject` in v2.4.0, where
      the flags now mean "use these instead of generating any". Through
      v2.3 they were rejected outright.
- [x] **#69** — Traefik needs the Service annotated before it will speak
      HTTPS to a backend. Generalised to `--service-annotations` in v2.4.0:
      the issue asked for Traefik's key gated on `--tls`, but `--tls` is a
      no-op now and the annotation describes the local service's protocol,
      not ktunnel's channel.
- [x] **#96** — answered by the multi-replica decision in v2.2.
- [x] **#80** — answered first by [docs/security.md](docs/security.md) in
      v2.2, and then properly: the bearer token is on by default as of
      v2.4.0.
- [x] **#171**, **#115** — fixed in v2.2.
- [x] **#120**, **#94** — `--reuse` adopts instead of overwriting, and cleans
      up only what it created.

---

## Not planned

Saying no keeps the pitch at the top of this page true. These are decisions,
not tasks.

- **Web UI** (#42) — a different product with a different threat model.
- **UDP** — `--scheme udp` is accepted and ignored today; the honest fix is
  to reject it, not to implement a datagram tunnel over a TCP stream.
- **Session resumption across a reconnect** — when the tunnel drops, open TCP
  connections through it end, the same as when any proxy restarts. Resuming
  them needs a session-resumption protocol on both sides, which is more
  machinery than a development tool should carry.
- **Replacing Telepresence or mirrord** — they intercept traffic with far more
  cluster machinery. ktunnel's reason to exist is that it does not.
