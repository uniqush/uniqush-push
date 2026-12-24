# Running uniqush-push

[conf/uniqush-push.conf](../conf/uniqush-push.conf) documents the settings, and
[api.md](api.md) is the API reference. This page covers what to decide before
relying on a server in production.

## Access to the API

The API has no authentication unless you set `token_file`, and anything that can
reach `/addpsp` can decide where a service's pushes go. Bind `[WebFrontend] addr`
to localhost, which is the default, set a bearer token, or listen on a unix
socket; see [Authentication](api.md#authentication).

With Docker, the commented example in [compose.yaml](../compose.yaml) sets a
token (needs Compose 2.23.1 or newer). It passes the token from `.env` as a
secret the image's user can read, and mounts a config with `token_file` over the
image's own, since the config is the only place to set it. Requests then need
`-H "Authorization: Bearer $UNIQUSH_API_TOKEN"` after `. ./.env`, except
`/health`.

## Redis

Every subscription lives in Redis, and by default Redis only snapshots
periodically. Enable
[persistence](https://redis.io/docs/latest/operate/oss_and_stack/management/persistence/),
and back it up. compose.yaml turns on the append-only file.

`[Database] host`, `port` and `password` name the server (`port=0` means the
default, 6379). `slave_host` and `slave_port` route reads to a replica.
[`/removed`](api.md#removed) needs Redis 5.0 or newer. Redis Cluster and
twemproxy are not supported.

## systemd

The `.deb` and `.rpm` install a unit at
`/lib/systemd/system/uniqush-push.service`, and do not enable it, because
uniqush needs a Redis to talk to. When the config is ready:

```
systemctl enable --now uniqush-push
systemctl status uniqush-push
```

It runs under a transient unprivileged user (`DynamicUser`), so there is no
account to create, and systemd creates `/var/log/uniqush` for it. Adjust it with
`systemctl edit uniqush-push` rather than by editing the unit, which a package
upgrade replaces. That user cannot read files only root can, such as a token file
or a provider's credentials; the comments in
[the unit](../conf/systemd/uniqush-push.service) show how to pass one with
`LoadCredential`.

The release tarball does not include the unit, because its `install.sh` puts the
binary in `/usr/local/bin` while the unit runs `/usr/bin/uniqush-push`. If you
install that way or from source, copy
the unit from the source tree and point
`ExecStart` at your binary.

## Logging

`logfile` sets where uniqush logs. Each section has a `loglevel`: `alert`,
`error`, `warn`, `info` (also spelled `standard` or `verbose`) or `debug`.

## Health checks

[`/health`](api.md#health) answers `200` when Redis is reachable and `503` when
it is not. Point a readiness probe at it, not a liveness probe, which would
restart every uniqush over and over during a Redis outage:

```yaml
readinessProbe:
  httpGet:
    path: /health
    port: 9898
```

The Docker image has no curl, so its `HEALTHCHECK` runs
`uniqush-push -healthcheck`, which asks `/health` on the `addr` in the config,
unix sockets included, and exits `0` on a `200` and `1` otherwise. Docker only
marks the container unhealthy; it does not restart it. To use your own config,
mount it over `/etc/uniqush/uniqush-push.conf` instead of passing `-config`,
since the `HEALTHCHECK` reads that path.

[`/metrics`](api.md#metrics) has counters for Prometheus.

## Timeouts

`request_timeout` is how many seconds one request to a push service has to
complete. Set it in that service's section: `[apns]`, `[fcm]`, `[gcm]`,
`[webpush]` or `[unifiedpush]`. The default is 20 for APNs and 30 for the rest.
A value outside 1-300 falls back to the default.

`/push` answers when the push services do, so set this below the timeout of the
client calling `/push`. A stalled push is then reported as a failure you can
retry, rather than after the client has given up. Raise it for a slow link, or
for Web Push subscribers with self-hosted push servers.

## Where pushes may go

**Web Push and UnifiedPush.** The destination comes from whoever called
`/subscribe`, so uniqush refuses by default to POST to addresses that are not
globally routable: loopback, RFC 1918, link-local (including the
`169.254.169.254` cloud metadata endpoint), and the IPv6 equivalents. Redirects
are never followed, and the check runs on every connection uniqush opens, so DNS
rebinding does not defeat it. A NAT64 network that uses its own prefix instead
of `64:ff9b::/96` makes private IPv4 addresses look public, so it needs an
egress firewall rule as well.

To push to a self-hosted server on a private network, set
`allow_private_addresses=true` in `[webpush]` or `[unifiedpush]`, ideally with
an `allowed_hosts` list.

**APNs.** A provider's `endpoint` receives device tokens, payloads and, for a
certificate provider, the client certificate. uniqush refuses any host outside
`push.apple.com`, both at `/addpsp` and before every push. To use a simulator or
a relay, opt in:

```
[apns]
allow_non_apple_endpoints=true
```

Prefer `cacert` to `skipverify` for verifying that endpoint: the certificate and
hostname are still checked. `skipverify` is refused for Apple's own hosts.
