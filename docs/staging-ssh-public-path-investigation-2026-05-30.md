# Staging SSH Public Path Investigation - 2026-05-30

Status: public IPv4 SSH path blocked before the app; recommended fix is a
dedicated Fly IPv4 for raw SSH/TCP.

This report separates the public SSH path from Fly's private proxy path for
`snailmail-staging`. Do not add invite codes, provider keys, database URLs,
checkout tokens, addresses, letter contents, or raw key fingerprints to this
document.

## Question

Web Checkout reported that public SSH to staging closed before key exchange:

```text
ssh -vvv -tt -p 23234 invite-<redacted>@snailmail-staging.fly.dev
```

Fly logs from the same proof window also showed some SSH/Wish session entries,
including invite-shaped usernames. This investigation checks whether those log
entries prove the public SSH path, or whether they came from Fly's private proxy
or another internal path.

## Current App State

Read-only Fly status:

```text
App: snailmail-staging
Owner: stamps-sh
Hostname: snailmail-staging.fly.dev
Image: snailmail-staging:deployment-01KSX9FXE86SSTS29QEV3ECNES
api:  version 5, iad, started, 1/1 checks passing
sshd: version 5, iad, started, 1/1 checks passing
```

Public IP posture:

```text
flyctl ips list -a snailmail-staging

v6  2a09:8280:1::11d:4c50:0  public ingress (dedicated)
v4  66.241.124.253           public ingress (shared)
```

DNS:

```text
A     66.241.124.253
AAAA  2a09:8280:1::11d:4c50:0
```

The checked-in SSH service is raw TCP with no Fly handler:

```toml
[[services]]
  processes = ["sshd"]
  internal_port = 23234
  protocol = "tcp"

  [[services.ports]]
    port = 23234
```

## Public Path Test

Command shape used while tailing Fly logs:

```bash
ssh -vvv -tt \
  -i "<temporary-disposable-key>" \
  -p 23234 \
  -o BatchMode=yes \
  -o PreferredAuthentications=publickey \
  -o ConnectTimeout=10 \
  -o ServerAliveInterval=5 \
  -o ServerAliveCountMax=1 \
  -o StrictHostKeyChecking=accept-new \
  -o UserKnownHostsFile="<temporary-known-hosts>" \
  invite-<redacted>@snailmail-staging.fly.dev true
```

Observed public result:

```text
debug1: Connecting to snailmail-staging.fly.dev [66.241.124.253] port 23234.
debug1: Connection established.
debug1: Local version string SSH-2.0-OpenSSH_9.9
kex_exchange_identification: Connection closed by remote host
Connection closed by 66.241.124.253 port 23234
```

Fly log observation for this public attempt:

```text
No new Wish logging.Middleware() connect event appeared.
No ssh auth rejected log appeared.
No remote SSH server banner reached the client.
```

Conclusion: the public IPv4 TCP connection reaches Fly's shared edge, then
closes before `snailmail-sshd` receives the SSH session. This is not an app auth
rejection and not a TUI/TTY failure.

## IPv6 Note

The app has a dedicated public IPv6 address. The local proof environment could
not validate that path with SSH:

```text
debug1: Connecting to snailmail-staging.fly.dev [2a09:8280:1::11d:4c50:0] port 23234.
debug1: connect to address 2a09:8280:1::11d:4c50:0 port 23234: No route to host
ssh: connect to host snailmail-staging.fly.dev port 23234: No route to host
```

That means IPv6 may work for operators with IPv6 connectivity, but it is not a
reliable staging proof path from this operator environment and should not be the
only Web Checkout handoff path.

## Private Proxy Comparison

Command shape:

```bash
flyctl proxy 25234:23234 -a snailmail-staging

ssh -vvv -tt \
  -i "<temporary-disposable-key>" \
  -p 25234 \
  -o BatchMode=yes \
  -o PreferredAuthentications=publickey \
  -o StrictHostKeyChecking=accept-new \
  -o UserKnownHostsFile="<temporary-known-hosts>" \
  invite-<redacted>@localhost true
```

Observed private proxy result:

```text
debug1: Connecting to localhost [127.0.0.1] port 25234.
debug1: Connection established.
debug1: Remote protocol version 2.0, remote software version Go
debug1: SSH2_MSG_KEXINIT sent
debug1: SSH2_MSG_KEXINIT received
debug1: SSH2_MSG_KEX_ECDH_REPLY received
debug1: Server host key: <redacted-keytype> SHA256:<redacted>
debug1: SSH2_MSG_SERVICE_ACCEPT received
debug1: Offering public key: <redacted> ED25519 SHA256:<redacted> explicit
debug1: Authentications that can continue: <redacted>
debug1: No more authentication methods to try.
invite-<redacted>@localhost: Permission denied (publickey).
```

Fly log observation for the private attempt:

```text
ssh auth rejected: invite required for SHA256:<redacted>
```

Conclusion: the private proxy path reaches `snailmail-sshd`, reaches the Wish
SSH stack, completes key exchange, and gets to auth. That proves the process is
alive and the command can reach Wish through Fly's private network. It does not
prove the public IPv4 path.

## Log Interpretation

The invite-shaped usernames visible in app logs during the proof window should
be treated as staging secrets and disposable values. They came from connections
that reached the app over private/internal addressing and should not be used as
evidence that public IPv4 SSH worked.

For future proof reports, record only:

```text
invite-<redacted>
SHA256:<redacted>
<redacted-email-or-operator-id>
```

Rotate the staging invite code after this proof window because Wish logs include
the SSH username, and the invite code is encoded in that username.

## Root Cause

The current public IPv4 address is a Fly shared IPv4. Fly's public network docs
state that shared IPv4 can serve TCP ports other than 80 and 443 only when the
TLS handler is used, while dedicated IPv4 is appropriate for a non-HTTP protocol
that does not use TLS or for raw TCP.

SSH is not compatible with Fly TLS termination on this port because the client
expects the SSH server banner and key exchange, not a TLS handshake. The
staging config is correctly using raw TCP passthrough for the app protocol, but
raw SSH/TCP on a non-80/443 port needs a dedicated IPv4 for IPv4 clients.

Reference:

```text
https://fly.io/docs/networking/services/
```

## Recommended Fix

Owner/platform should approve the paid dedicated IPv4 before changing the public
staging entrypoint:

```bash
flyctl ips allocate-v4 -a snailmail-staging
flyctl ips list -a snailmail-staging
```

After the dedicated IPv4 is assigned, rerun the public SSH proof while tailing
Fly logs:

```bash
flyctl logs -a snailmail-staging

ssh -vvv -tt -p 23234 invite-<redacted>@snailmail-staging.fly.dev
```

Expected diagnostic outcome for an invalid key or invite should be one of:

```text
Wish logging.Middleware() records a connect event for invite-<redacted>.
The app logs ssh auth rejected with redacted key material.
The SSH client receives the Go/Wish server banner before auth rejection.
```

If DNS for `snailmail-staging.fly.dev` does not immediately resolve to the
dedicated IPv4, use the dedicated IPv4 directly for the first diagnostic, then
wait for the `.fly.dev` answer to converge before handing the hostname back to
Web Checkout.

Do not use a shared IPv4 plus Fly's TLS handler for this SSH service. That would
change the protocol expected by OpenSSH clients and would not preserve the
terminal checkout entrypoint.

## Guardrails Preserved

```text
External resources created: no
Dedicated IPv4 allocated: no
Checkout created: no
Stripe test checkout run: no
Web Checkout --apply run: no
Payment read-model flip: no
Fulfillment worker loop: no
Fulfillment live sends: no
Live Lob sends: no
Secrets committed or printed in this report: no
```
