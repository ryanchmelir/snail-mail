# Staging SSH Dedicated IPv4 Proof - 2026-05-30

Status: public SSH hostname reaches Wish after dedicated IPv4 allocation and
shared IPv4 release.

This report records the owner-approved public SSH fix for `snailmail-staging`.
Do not add invite codes, provider keys, database URLs, checkout tokens,
addresses, letter contents, or raw key fingerprints to this document.

## Actions Taken

Allocated the owner-approved paid dedicated IPv4:

```bash
flyctl ips allocate-v4 -a snailmail-staging --yes
```

Result:

```text
Dedicated IPv4: 137.66.13.150
Cost shown by flyctl: $2/mo
```

The app still had its old shared IPv4 attached after allocation, and the
hostname continued resolving to the shared address. Because raw SSH/TCP on
`23234` cannot work through Fly shared IPv4, the obsolete shared IPv4 was
released from this app:

```bash
flyctl ips release -a snailmail-staging 66.241.124.253
```

Current IP posture:

```text
v4  137.66.13.150           public ingress (dedicated, $2/mo)
v6  2a09:8280:1::11d:4c50:0 public ingress (dedicated)
```

DNS after convergence:

```text
A     137.66.13.150
AAAA  2a09:8280:1::11d:4c50:0
```

There was a short DNS/cache convergence window where local clients still saw
the released shared IPv4. During that window, HTTPS and SSH clients using the
stale A record failed. After resolver cache refresh, HTTPS health returned to
`ok` and public SSH used the dedicated IPv4.

## Public SSH Proof

The final public hostname diagnostic used a temporary disposable key and an
invite-shaped username that is redacted here:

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

Observed client result:

```text
debug1: Connecting to snailmail-staging.fly.dev [137.66.13.150] port 23234.
debug1: Connection established.
debug1: Local version string SSH-2.0-OpenSSH_9.9
debug1: Remote protocol version 2.0, remote software version Go
debug1: SSH2_MSG_KEXINIT sent
debug1: SSH2_MSG_KEXINIT received
debug1: SSH2_MSG_KEX_ECDH_REPLY received
debug1: Server host key: <redacted-keytype> SHA256:<redacted>
debug1: SSH2_MSG_SERVICE_ACCEPT received
debug1: Offering public key: <redacted> ED25519 SHA256:<redacted> explicit
debug1: Authentications that can continue: <redacted>
invite-<redacted>@snailmail-staging.fly.dev: Permission denied (publickey).
```

Observed Fly log result:

```text
ssh auth rejected: invite required for SHA256:<redacted>
```

Conclusion: public SSH to `snailmail-staging.fly.dev:23234` now reaches the
Go/Wish SSH server and the app auth path. This resolves the earlier failure
where the public path closed before key exchange.

## Invite Rotation

The staging invite secret was rotated after proof because invite codes are
embedded in SSH usernames and appear in app logs.

Command shape:

```bash
printf 'SNAILMAIL_INVITE_CODES=<generated-not-recorded>\n' \
  | flyctl secrets import -a snailmail-staging
```

Result:

```text
SNAILMAIL_INVITE_CODES: deployed
api:  version 6, iad, started, 1/1 checks passing
sshd: version 6, iad, started, 1/1 checks passing
```

The generated replacement invite value is not recorded in repo docs, logs, or
chat. Before Web Checkout runs an interactive TUI proof, the owner must set a
fresh operator-known invite code through Fly secrets or another approved secret
channel.

Post-rotation public SSH was rechecked against the current `sshd` Machine and
again reached the Go/Wish SSH server before expected auth rejection.

## Verification

```text
curl -fsS https://snailmail-staging.fly.dev/healthz: ok
nc -vz -w 10 snailmail-staging.fly.dev 23234: succeeded
flyctl status -a snailmail-staging: api and sshd version 6, 1/1 checks passing
SNAILMAIL_INVITE_CODES: deployed
```

Runtime guardrail check from the API Machine:

```text
fulfillment_enabled=false
live_sends=false
worker_loop=false
payment_provider=stripe
address_provider=fake
```

## Web Checkout Handoff

Use this public SSH entrypoint after the owner sets a fresh operator-known
invite code:

```text
SSH host: snailmail-staging.fly.dev
SSH port: 23234
Public IPv4: 137.66.13.150
IPv4 posture: dedicated
Shared IPv4: released
Expected SSH behavior: Go/Wish banner, key exchange, then invite/key auth
```

Run shape:

```bash
ssh -tt -p 23234 invite-<owner-known-code>@snailmail-staging.fly.dev
```

Do not record the invite code, raw checkout URL, provider secrets, database
URL, full addresses, or letter contents in the proof report.

## Guardrails Preserved

```text
External paid resource created: dedicated IPv4 only, owner-approved
Checkout created: no
Stripe test checkout run: no
Web Checkout --apply run: no
Payment read-model flip: no
Fulfillment worker loop: no
Fulfillment live sends: no
Live Lob sends: no
Secrets committed or printed in this report: no
```
