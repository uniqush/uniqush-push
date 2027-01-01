uniqush-push NEWS

Unreleased
----------

ADM:

- Bugfix: Services sharing a `clientid` used each other's provider, so a removed device was listed under the
  wrong service. Refreshing the access token during other pushes could also crash uniqush.

FCM:

- Bugfix: A push that needed a new access token was lost if Google's token endpoint answered 429 or 5xx or the
  connection to it failed, and waited forever if the endpoint did not answer. The token request now times out
  after 30 seconds, and these failures are retried. Devices waiting for the same token share one failed request.

Configuration:

- Bugfix: An inline comment after a `[section]` header is now treated as a comment instead of being appended to
  the previous option or rejected as an unparseable line.

23 Dec 2026, uniqush-push 2.12.1
--------------------------------

Health checks:

- Bugfix: The health probe uses IPv6 loopback when the server listens on the IPv6 wildcard address.

UnifiedPush / Web Push:

- Bugfix: A failed connection to a subscription's endpoint, or an endpoint that did not parse, no longer puts
  the endpoint in the log or the `/push` and `/subscribe` error. The endpoint lets anyone push to that browser.
  The error keeps the HTTP method and the cause, such as `connection refused`.

Configuration:

- Bugfix: Configuration files saved with a UTF-8 byte order mark now load.

ADM:

- Bugfix: A device ADM reported `Unregistered` was not removed, and not listed in `/removed`. It now is,
  with `vendorReason`.

Push delivery:

- Bugfix: Windows now retries connection refusals and resets reported by Winsock.

FCM:

- Bugfix: An FCM 5xx answer without a JSON body, such as an HTML 502, is now retried.

29 Oct 2026, uniqush-push 2.12.0
--------------------------------

REST API:

- New field: removals in `/push` and `/removed` include an optional `vendorReason`, preserving the push
  service's own code, such as `BadDeviceToken` or `SENDER_ID_MISMATCH`. The existing removal
  decisions and uniqush's `reason` codes are unchanged.

FCM:

- Bugfix: A device FCM reported gone was not removed, and not listed in `/removed`, since 2.11.0.

APNs:

- New feature: `uniqush.urgency` sets `apns-priority`: `very-low` and `low` use priority 5, while `normal` and
  `high` use priority 10. Background pushes always require priority 5, so an explicit `normal` or `high` urgency
  is rejected. Without `uniqush.urgency`, APNs keeps deriving priority from `uniqush.apns_push_type`.
- Bugfix: `/push` reports Apple's result for each device, including removals, instead of reporting
  success before interpreting the response. One failed device no longer hides successful devices in the same push.

Push delivery:

- Bugfix: Transient connection failures to APNs, FCM and Web Push now retry with the existing backoff. DNS not-found,
  endpoint-policy and TLS certificate verification failures remain permanent.


28 Oct 2026, uniqush-push 2.11.1
--------------------------------

Security:

- Bugfix: Web Push checked an endpoint's addresses from one DNS lookup and then connected using another, so a
  DNS server that answered the two differently could get a push sent to a private address such as
  `169.254.169.254`. uniqush now checks the address it actually connects to.
- Bugfix: Web Push treated IPv6 addresses that carry an IPv4 address, such as NAT64's `64:ff9b::a9fe:a9fe`
  (169.254.169.254) and 6to4's `2002::/16`, as public. On a network with NAT64, such as an IPv6-only cloud subnet
  with DNS64, an endpoint resolving to one reached the private IPv4 address, and DNS64 makes one from an ordinary
  A record. uniqush now judges the IPv4 address inside. It also refuses `0.0.0.0/8`, `fec0::/10`, `64:ff9b:1::/48`
  and the IPv6 documentation, discard-only, benchmarking and SRv6 ranges.

UnifiedPush / Web Push:

- Bugfix: Endpoint DNS validation now counts against `request_timeout`; a slow lookup could previously add
  time beyond `request_timeout`.


20 Oct 2026, uniqush-push 2.11.0
--------------------------------

Security:

- Bugfix: Releases and the Docker image are built with Go 1.27.3, whose crypto/x509 rejects any certificate chain
  through the eight eMudhra intermediate CAs whose private keys were compromised (CVE-2026-111943). uniqush
  verifies APNs, FCM, ADM and every Web Push endpoint against the system roots, so a certificate issued with one
  of those keys could otherwise have let an attacker intercept its connections, provider tokens included. If you
  build uniqush yourself, use Go 1.27.3 or 1.26.10 or newer.

REST API:

- New feature: `[WebFrontend] token_file` names a file holding a bearer token that every endpoint but `/health`
  then requires, `/metrics` included. A request without it is answered 401, and `/health` leaves out the version
  and redis's error. Without `token_file` the API is unauthenticated as before, and uniqush warns when that is on
  a non-loopback address.
- New feature: `[WebFrontend] addr=unix:/path/to.sock` listens on a unix socket, with the mode in `socket_mode`
  (default `0660`). A socket file left by an unclean exit is replaced; one still in use is not.
- New feature: `/push` reports each device it removed because the push service said it was gone in
  `droppedDetails[].removed`, with the `devid` given at `/subscribe` and the endpoint, device token or registration
  id that was rejected. `/removed?service=...&since=<cursor>` lists every such removal, including the ones made by a
  retry or by an APNs answer read after `/push` responded, so a caller can keep its own device records in step. Each
  service keeps its newest 100000; the log needs Redis 5.0 or newer. A device is removed only if its record is still
  the one the push read, so one re-subscribed in the meantime keeps its new subscription.
- New feature: A `/push` by `delivery_point_id` reports each id none of the named subscribers has as `UNIQUSH_NOT_SUBSCRIBED`
  in `droppedDetails`, rather than skipping it.
- Bugfix: The `/push` response is serialized under the lock retries add to it under, so a retry finishing at the
  same time no longer races with it.
- Bugfix: A device whose first attempt is being retried is in the `/push` response's `failureDetails`, and counted
  in `failureCount`, with the new code `UNIQUSH_PUSH_RETRYING` and the push service's answer in `errorMsg`. It used to
  be left out, so a push whose only device was retrying answered with an empty response.
- Bugfix: A push refused before any device is tried, for a bad `ttl`, `msggroup`, `uniqush.urgency` or an oversized
  payload, names the request's subscribers in `failureDetails`, and the device when the push named exactly one
  `delivery_point_id`, rather than an empty `subscriber` and `Unknown`. The log line names them too.
- Bugfix: A `/push` by `delivery_point_id` no longer sends the ids to the device. Every backend copied them into
  the payload it built, for example as a top-level `delivery_point_id` key beside `aps` for APNs.

APNs:

- Change: `msggroup` on `/push` is sent as `apns-collapse-id`, so iOS shows notifications with the same group
  as one, as FCM and ADM already did with it. A `msggroup` over Apple's 64 bytes, or with a control character,
  now fails the push.

FCM:

- Change: `projectid` is optional for `fcm` providers, and defaults to the `project_id` in `credentialsfile`,
  including for a provider already stored without one, such as by the Klippa fork's 3.0.4. Those would have
  failed every push with `NoProjectID`. Providers from the fork's earlier releases need one `/addpsp` with
  `replace=true`; see docs/upgrading.md.

UnifiedPush / Web Push:

- New feature: `ttl`, `msggroup` and the new `uniqush.urgency` on `/push` set the RFC 8030 `TTL`, `Topic` and
  `Urgency` headers, including with `uniqush.payload.webpush`. Without them a push goes out as before: a
  12-hour TTL, no topic and normal urgency.
- Change: A `ttl` that is not a number of seconds (`1h`), a `msggroup` that is not up to 32 characters of
  `A-Z`, `a-z`, `0-9`, `-` and `_` (`chat:42`), or an unknown `uniqush.urgency` now fails the push. They used
  to be passed harmlessly in the body.
- Change: `ttl` and `msggroup` are no longer copied into the generated JSON body, as with FCM and ADM, so a
  push carrying nothing else now fails as an empty payload.
- Change: `/previewpush` rejects the same parameters `/push` does, for APNs and Web Push.
- Change: `/addpsp` checks the `subscriber` (VAPID contact) of a `webpush` or `unifiedpush` provider, and accepts
  an email address, a `mailto:` URI or an `https:` URL. Anything else, such as an `http:` URL or a name without an
  `@`, is refused rather than signed as an invalid `mailto:` contact. Stored providers are unchanged; one stored
  with a contact that is now refused keeps pushing and can still be removed with `/rmpsp`, and `/addpsp` with
  `replace=true` and a valid contact fixes it.

Packaging:

- New feature: `uniqush-push -healthcheck` exits 0 if the server on the config's `addr` answers `/health` with a
  200, and the Docker image and `compose.yaml` use it as their healthcheck, since the image has no curl.
  `compose.yaml` pulls `:latest`, so its healthcheck needs 2.11.0 or newer.
- New feature: `compose.yaml` has a commented example of requiring a bearer token: the token is passed from `.env`
  as a secret owned by the image's user with mode 0400, and a mounted config sets `token_file` to it.
- Bugfix: The .deb and .rpm mark `/etc/uniqush/uniqush-push.conf` as a config file, so upgrading keeps a changed
  one, `token_file` included, instead of overwriting it with the stock config. Upgrading a .deb from 2.10.0 or
  earlier asks about it once if it was edited, and replaces it silently if not; for an unattended upgrade, pass
  `-o Dpkg::Options::=--force-confold` to apt-get to keep the edited one.
- Change: `build/build-uniqush-push.sh` is gone. It cloned over SSH and used `go get`, and the release workflow
  builds the packages without it.


20 Oct 2026, uniqush-push 2.10.0
--------------------------------

REST API:

- New feature: `/metrics` reports push results by service, push service type and outcome, abandoned retries,
  requests per endpoint, redis reachability and the `/stats` counts in the Prometheus text format. (#299)

ADM:

- Bugfix: A push whose message couldn't be built right after an access-token refresh no longer reuses the
  refresh's result, which raced with its reader and could report the refresh as the push's error. (#337)

Packaging:

- New feature: `compose.yaml` runs the Docker image with a persistent redis, for trying uniqush with
  `docker compose up`. The README's new quickstart walks through it.


08 Oct 2026, uniqush-push 2.9.1
-------------------------------

Security:

- Bugfix: Updated golang.org/x/net to v0.60.0 for five HTTP/2 vulnerabilities (GO-2026-6603, -6610, -6611, -6612,
  -6617), and build releases and the Docker image with Go 1.27, since Go 1.25 no longer gets security fixes.
  Building now requires Go 1.26 or newer (was 1.25).

Packaging:

- New feature: A Docker image for linux/amd64 and linux/arm64 at `ghcr.io/uniqush/uniqush-push`, tagged with
  each release (`:latest`, `:X.Y`, `:X.Y.Z`) and as `:edge` from master. It listens on port 9898 and expects
  redis at the host `redis`; mount a config over `/etc/uniqush/uniqush-push.conf` to change either.
- Bugfix: The Dockerfile builds again. It was based on CentOS 7 and `go get`, neither of which still works.

23 Sep 2026, uniqush-push 2.9.0
-------------------------------

The longer version, for operators, is in [docs/upgrading.md](docs/upgrading.md#upgrading-from-280).
No device needs to re-subscribe. **Action required:** run `/rebuildsubscriberindex` once (see Redis).

APNs:

- New feature: `/subscribe` accepts a per-device `bundleid`, overriding the provider's, so one certificate can
  serve an app and its other builds from one service. An empty `bundleid` clears it.
- Bugfix: `mutable-content`, `category`, `thread-id` and `target-content-id` go inside `aps`, where iOS reads
  them, rather than beside it. `interruption-level` and `relevance-score` are supported, and numbers are sent
  as numbers.
- Bugfix: `uniqush.payload.apns` accepts `content-available` as the number `1`, the form Apple documents.
- Change: `/addpsp` records `environment` (`production` or `development`) instead of `addr`. `addr` is still
  accepted, and providers stored with one are still routed by it.
- Removal: The binary protocol and the feedback service client, which Apple shut down in 2021.
  `uniqush.http2=0` is still accepted but does nothing. `pool_size` in `[apns]` is ignored.

FCM:

- New feature: `uniqush.priority` on `/push` (`high` or `normal`) sets FCM's `android.priority`.

UnifiedPush / Web Push:

- Change: The RFC 8188 record size is now 4096 (was 2048), so messages are 4096 bytes on the wire and a payload
  may be up to 3993 bytes. Clients built on google/tink's `apps-webpush` could not read 2048.
- New feature: `record_size` in `[webpush]` and `[unifiedpush]`; `record_size=2048` halves egress.
- Bugfix: `allow_private_addresses` and `allowed_hosts` are re-read on every reconfiguration, so deleting one
  closes what it opened.

Redis:

- Change: Wildcard pushes (`subscriber=alice.*`) look at one service's subscribers instead of the whole
  database. **Run `/rebuildsubscriberindex` once after upgrading, when no 2.8.0 instance is left sharing the
  database**, and again if you downgrade and come back. Until then wildcard pushes still work but are slow and
  log an error, and `/stats` refuses to answer. New installations need nothing.
- Change: Subscribing and unsubscribing are atomic, so a crash or dropped connection cannot leave them half
  done. The `delivery.point.counter:` keys are no longer written; leftovers are harmless.
- Change: A `*` in a service name is refused. Only `/nrdp` ever let one through.
- Bugfix: Wildcard pushes and `/rebuildserviceset` page through `SCAN` instead of running `KEYS`, which blocked
  redis for every other client while it walked the keyspace.
- New feature: `/checkdb` reports `unreferenced_delivery_point` (left by an interrupted `/subscribe`),
  `index_not_built`, `missing_index_entry` and `stale_index_entry`.

REST API:

- New feature: `/stats` counts subscribers and devices per service and push service type, optionally only
  those who re-subscribed `since` a given time.
- New feature: `/rebuildsubscriberindex`. Safe on a live server and to run more than once.
- New feature: `/health` answers `200` when redis responds and `503` when it does not, for a load balancer's
  readiness probe. It deliberately does not probe Apple or Google.
- New feature: `/unsubscribe` accepts `alldevices=1` to remove every device a subscriber has in a service,
  given only `service` and `subscriber`.
- Bugfix: `/subscribe` and `/unsubscribe` reject a subscriber of only commas instead of crashing the request.
- Security: `/psps` no longer reports credentials: VAPID private keys, ADM client secrets and access tokens
  are `[redacted]`. The API is still not safe to expose: `/subscriptions` and `/push` remain open.
- Security: `/subscriptions` omits a Web Push subscription's `auth` secret unless
  `include_subscription_secrets=1` is passed. Together with `endpoint` and `p256dh` it is enough to push to
  that browser without uniqush.

Logging:

- Bugfix: An error about one device names that device, rather than `Subscriber=Unknown DeliveryPoint=Unknown`.
- Bugfix: Log why a push is being retried, including the Web Push server's response body.
- Bugfix: Fatal messages are no longer garbled when `log=off`.

Startup and configuration:

- Change: uniqush refuses to start when the system root certificates cannot be loaded. It used to start and
  then fail every push.
- Bugfix: uniqush exits non-zero when it cannot start, so `Restart=on-failure` and `docker run` see the failure.
- Bugfix: A config file that fails to read part way through is an error, not a partial configuration.
- New feature: `request_timeout`, in seconds, in `[apns]`, `[fcm]`, `[gcm]`, `[webpush]` and `[unifiedpush]`.
  Defaults are unchanged: 20 for APNs, 30 for the rest.

Packaging:

- New feature: The `.deb` and `.rpm` install a systemd unit, not enabled. It runs as a transient unprivileged
  user and restarts on failure. (Prompted by @p365labs, #146)
- Change: The shipped config logs to `/var/log/uniqush/uniqush-push.log` (was `/var/log/uniqush`). An upgrade
  keeps your existing config; fix `logfile` there before enabling the unit.
- Bugfix: Releases carry the licenses of the modules they bundle, in `THIRD-PARTY-LICENSES`.

Maintenance:

- The logger and config parser now live in this repository (`log/`, `conf/`) instead of the archived
  `github.com/uniqush/log` and `github.com/uniqush/goconf`; `go.mod` requires nothing else owned by uniqush.
  Parsing is unchanged.
- Update `golang.org/x/crypto` to v0.55.0.

Changes to APIs (embedders only):

- `db.PushDatabase` gains `Ping`, `PrepareSubscriberIndex` (call once before serving, as `Run` does),
  `RebuildSubscriberIndex`, `SubscriberStats` and `RemoveAllDeliveryPointsFromService`.
  `GetPushServiceProviderDeliveryPointPairs` takes a `requestID` before its logger.
- `push.DestinationOf(err)` returns the delivery point an error is about. `ErrorReport`, `BadNotification` and
  `ConnectionError` gain a `Destination` field, set by new `...ForDeliveryPoint` constructors.
- Import `github.com/uniqush/uniqush-push/log` and `.../conf` in place of the old packages. Log level constants
  are renamed (`LOGLEVEL_INFO` is `LevelInfo`), and `MultiLogger`, `WriteConfigFile` and the rest of the config
  writing API are dropped. `HasOption` and `GetOptions` no longer consult the default section.

03 Sep 2026, uniqush-push 2.8.0
-------------------------------

The longer version of everything below, for operators, is in
[docs/upgrading.md](docs/upgrading.md). No device needs to re-subscribe.

APNs:

Anyone running uniqush for APNs should treat this as a required upgrade: 2.7.0
could not deliver an iOS notification at all. The changes are verified against
a conformance simulator and Apple's sandbox, but not yet against a real device;
see docs/apns-verification-plan.md.

- Bugfix: Use the HTTP/2 API by default. Apple shut the binary protocol down on 31 March 2021.
  `uniqush.http2=0` still selects it and logs a deprecation warning; it will be removed in a future release.
- Bugfix: Send the `apns-push-type` header, and derive `apns-priority` from it instead of hardcoding 10.
  Background pushes were previously either silently discarded (iOS 13+) or rejected with `BadPriority`.
- Bugfix: Classify APNs failures instead of treating every one as a `BadNotification` and dropping the push.
  Transient reasons are retried; credential and configuration reasons are reported against the provider.
- Bugfix: Also unsubscribe on `Unregistered`, `ExpiredToken` and `DeviceTokenNotForTopic`, not only `BadDeviceToken` and 410.
- Bugfix: Refuse `skipverify` for Apple's own hosts. It was silently ignored on the HTTP/2 path, so honouring it
  now would have disabled certificate verification against Apple.
- Bugfix: `Finalize` no longer deadlocks on the HTTP/2 client cache.
- New feature: Token (`.p8`) authentication. `/addpsp` accepts `authkey`, `keyid` and `teamid` as an
  alternative to `cert` and `key`. Tokens are signed deterministically, so any number of uniqush instances can
  share one key with nothing shared between them. (docs/adr/0001-deterministic-apns-provider-tokens.md)
- New feature: `uniqush.apns_push_type` on `/push` selects the push type (`alert`, `background`, `voip`, ...).
  `uniqush.apns_voip=1` still works and implies `voip`.
- New feature: Send a unique `apns-id` header per notification.
- New feature: `/addpsp` accepts `endpoint` and `cacert` for `apns`, so a simulator or relay can be used
  without disabling certificate verification.
- Security: A non-Apple `endpoint` is refused unless `allow_non_apple_endpoints=true` is set in `[apns]`.

FCM:

- Bugfix: Migrate to FCM's HTTP v1 API. Google decommissioned the legacy endpoint on 20 June 2024, so every
  Android push has been failing since. **Action required:** `/addpsp` now takes `projectid` and `credentialsfile`
  (a Firebase service-account JSON) instead of `apikey`, and all `data` values must be strings.
- Bugfix: Only `UNREGISTERED` and `SENDER_ID_MISMATCH` unsubscribe a device. v1 reports bad payloads as
  `INVALID_ARGUMENT`, so treating that as a dead device would have deleted working subscriptions.
- Maintenance: `gcm` is now an alias for `fcm`. Existing gcm providers and subscriptions keep working.

UnifiedPush / Web Push:

- New provider: `webpush`, also registered as `unifiedpush`. RFC 8030 delivery, RFC 8291 encryption and
  RFC 8292 VAPID, which is what UnifiedPush and browser Web Push use. See the README for setup.
- New feature: `uniqush-push -generate-vapid-keys` prints a VAPID key pair.
- Security: Pushes to non-globally-routable addresses are refused by default, since the destination comes
  from `/subscribe`. Relax per service with `allow_private_addresses` and `allowed_hosts` in the config.

Retries:

- Change: A push service's requested delay (`Retry-After`, or Apple's provider-token floor) now seeds the
  retry schedule for every backend. Previously the first retry was always 5 seconds and the push was
  abandoned past a minute regardless.
- Security: A requested delay is capped at 30 minutes, so a remote server cannot pin memory with a huge `Retry-After`.

Database:

- Bugfix: A read no longer deletes delivery points whose provider is missing. `/rmpsp` used to silently
  unsubscribe every device in the service on the next push, unrecoverably.
- New feature: `/addpsp` accepts `replace=true` to replace a provider whose credentials changed -- e.g. moving
  APNs from a certificate to a `.p8` -- without losing subscriptions. A delivery point's provider is now
  derived from its service and push service type rather than read from the stored binding; the binding is
  still written, so a rollback needs no repair. (docs/delivery-point-rebinding.md)
- New feature: `/checkdb` reports database inconsistencies. Read-only and lock-free, so it is safe to run
  against production. Run it before upgrading a database created before 2.6.0.

Maintenance:

- Building requires Go 1.25 or newer (was 1.14).
- Update `golang.org/x/net` from a 2020 revision to v0.57.0 (CVE-2023-44487, CVE-2023-45288). `govulncheck` runs in CI.
- Replace Travis CI with GitHub Actions; migrate `.golangci.yml` to the v2 format.
- `go test ./srv/apns/` drives the real HTTP/2 transport against a simulator that enforces Apple's documented
  contract; `go test -tags apns_live ./srv/apns/http_api/` probes Apple's real sandbox.

Changes to APIs (embedders only):

- `http_api.HTTPPushRequestProcessor.GetClient` now returns `(HTTPClient, func(), error)`.
  Call the second value exactly once to release the client; it is nil on the error path.
- `TryGetClient` is removed. It had been returning nil for every caller since the cache moved to a composite key.

25 Nov 2019, uniqush-push 2.7.0
-------------------------------

- Bugfix: Change from the deprecated `redis.FlushDb` alias to `redis.FlushDB` of go-redis (FlushDb is removed in the latest releases).
  This may require updating the version of go-redis that `uniqush-push` is built with
- Bugfix: Properly handle values of `sandbox` other than `sandbox=true` when creating push service providers. (#249)
  (This bug is not triggered when there is no `sandbox` query param)
- Bugfix: Fix possible incorrect subscription when sending API response for /push containing multiple subscriptions (pushes were sent correctly)
- Maintenance: Start using go modules
- Maintenance: Add documentation to source code

21 Jul 2018, uniqush-push 2.6.1
-------------------------------

- Maintenance: Fix various code style warnings from code linters (e.g. gometalinter). Refactor and document code.
- Bugfix: Fix the rare "No device" errors seen when retrying a push. (PR #222)
- Bugfix: Fix the regular expression used as a sanity check of subscriptions and services. (PR #222)
  The intended accepted characters for use in services and subscriptions were `a-z, A-Z, 0-9, -, _, @ or .`

  Forbid using the backtick in service and subscription names (this was accidentally permitted by the invalid regex).

  Continue allowing a few other invalid characters for now.
  Those may be deprecated in future releases.

18 Jul 2018, uniqush-push 2.6.0
-------------------------------

- Maintenance: Update GCM push URL to the equivalent https://fcm.googleapis.com/fcm/ endpoint (#210)
  Applications using GCM are unaffected by this change.
  (The old URL stop working in April 2019)
- Maintenance: Upgrade go-redis from v5 to v6.
- Get rid of excessive database locking when fetching subscriptions for a user.
- Make the APNS pool size configurable at runtime
- Stop overriding Gomaxprocs (removes a call to `runtime.GOMAXPROCS(runtime.NumCPU() + 1)`).
  This allows users to override this setting.
  This is no longer needed because the latest releases of Go have reasonable defaults for GOMAXPROCS.
- New feature: Add an optional `slave_host` and `slave_port` field to the uniqush db config.
  This may help with scaling if the redis master (or sharded redis masters) have high load,
  by performing read operations against the redis slave instead.

Changes to APIs:

- New feature: Prevent creating two **different** push service providers of the same service name and push service type in /addpsp. (#197)
  Updating mutable fields of existing PSP will continue to work.
- New feature: Add optional fields to subscriptions that clients can use to track information about an app with a subscription
  (`app_version`, `locale`, `subscribe_date`, `devid`, `old_devid` (device id)).

  These can be set in calls to `/subscribe`, and will be returned (if they exist) in calls to `/subscriptions`

  Note that the `subscribe_date` provided by the client must be a unix timestamp in seconds.

  - Uniqush-push currently does not use these for anything, but they are returned when fetching subscriptions.
  - `devid` can be used by clients to remove duplicate subscriptions (e.g. different regid/device token but the same device for GCM/APNS)
    if the same device id is seen in calls to /subscribe.
    (E.g. this can used in combination with subscribe_date to check which subscription was newer)
  - `old_devid` is only useful if you plan to change the way that device ids are generated in a newer release,
    and want to manually remove duplicate subscriptions if they arise (e.g. for APNS).
- If /subscriptions is called with `include_delivery_point_ids=1`, this
  will return unique string identifiers for each delivery point (as `delivery_point_id`) to use with `/push`
- Make the APNS worker pool size (for the binary API) configurable at runtime. (see example in conf/uniqush-push.conf)

  This controls the number of encrypted TCP connections to APNS (per active APNS Push Service Provider)
  that can run at a given time.

  This defaults to 13 and has a maximum of 50. The default should be reasonable for most use cases.
- `/push` now accepts an optional parameter `delivery_point_id` with a comma separated list of
  delivery point ids to push to, e.g.  `delivery_point_id="apns:abcdef0123456789"`
  to push to the single subscription with that delivery point id.

  Knowing the delivery point id allows clients to implement custom logic to invoke `uniqush-push`'s APIs.

  - For example, a client may wish to push different payloads (or not push at all)
    to endpoints running `app_version` 1.2.3 of your app or older.

    (or base the payload on the locale of the device, etc)

  This parameter only needs to be used if you want to push to some delivery points (for a subscriber) but not others.

01 Apr 2018, uniqush-push 2.5.0
-------------------------------

- Support "title", "title-loc-key", and "title-loc-args"
- Support larger APNS payloads.
  Support 5120 byte payloads for APNS voip pushes
  (Where the Cert is a VOIP cert and `uniqush.apns_voip=1` is part of
  the query params in the call to `/push`)
- Support more granular loglevel levels in uniqush config files:
  alert, error, warn/warning, standard/verbose/info, and debug.

07 Oct 2018, uniqush-push 2.4.0
-------------------------------

- New feature: Initial support for GCM/FCM "notification" pushes (Documented in PR #185).
  `uniqush.notification.gcm` and `uniqush.notification.fcm` can be used
  as fields for `/push`, with the JSON blob to send GCM/FCM for the
  optional "notification" message.
  "notification" messages will let GCM/FCM display the notification for you.
- Maintenance: Change from https://android.googleapis.com/gcm/send to
  https://gcm-http.googleapis.com/gcm/send (equivalent endpoints)
- Maintenance: Bump go version used to compile releases
- Maintenance: go 1.9+ is recommended for compiling and testing
- Bug fix: Improve logging subscriber name in failed API requests.

18 Jul 2017, uniqush-push 2.3.0
-------------------------------

+ New feature: Add /previewpush endpoint to preview the payload that would be
  generated and sent to push services. (Issue #140)
  This helps with debugging.
+ Maintenance: Update APNS binary provider API(default) from version 1 to version 2.
+ Maintenance: Upgrade to redis.v5 (Issue #143)
+ New provider: Add FCM support. (Issue #148)
  The parameters that would be provided to /addpsp, /subscribe, and /push are
  the same as they would be for GCM. (Replace "gcm" with "fcm" when following instructions)
+ New feature: Add support APNS HTTP2 API (Issue #157, PR #173)
  This gives more accurate results on whether a push succeeded,
  and should not impact Uniqush's performance.
  To set this up, call /addpsp (to create a new provider or modify an
  existing provider) with the same params you would use to create a new
  APNS endpoint for binary providers (including cert and key),
  in addition to providing `bundleid`.
  Currently, to make testing easy, each call to `/push` must be provided with
  the query param value `uniqush.http2=1`.
  Otherwise, uniqush continues to use the APNS binary provider API.
+ Maintenance: Use unescaped payloads for GCM and FCM.
  This allows larger payloads, avoiding escaping characters such as `<` and `>`

Fixes #134

go 1.8.3+ and an up to date version of golang.org/x/net/http2
are suggested (For the APNS HTTP2 API).

02 Nov 2016, uniqush-push 2.2.0
-------------------------------

- Add API endpoints for querying subscriptions (/subscriptions), available services (/services), and a migration API for building the services set (/rebuildserviceset)
- Allow for providing custom JSON payloads to ADM, APNS, and GCM
- Add feedback to indicate whether a delivery point was modified on push (thanks Clemens Fischer)
- Better connection pooling for the GCM implementation reduces memory footprint by about 90% for if(we)
- Migrate Redis implementation to redis.v3
- Automatically remove invalid PSPs if they are detected

09 Mar 2016, uniqush-push 2.1.0
-------------------------------

This release contains bugfixes, new APIs and improvements.

ChangeLog:
- _improvement_ Add new APIs for listing the subscriptions of a subscriber and for listing the services exist.
- _bugfix_ Fix concurrency issues in ADM, APNS.  Change the APNS implementation from a buggy connection pool to a reliable worker pool.
- _bugfix_ Fix a bug which would lead to an infinite loop in rare circumstances.
- _improvement_ Remove Go's default HTML escaping of JSON payloads, for APNS.  The APNS servers now render payloads with characters such as '"' properly.
- _improvement_ Add more details to error messages.
- _improvement_ Add enough buffer space for potential 100-byte APNS device tokens.

08 Mar 2016, uniqush-push 2.0.0
-------------------------------

This release contains a change to the response format, as well as bug fixes and improvements.

ChangeLog:
- _improvement_ Changed the response format of most APIs from logs to JSON.
  This allows clients to reliably parse results and errors from the API response.
  **This will break clients that parse the old format**
- _improvement_ Allow 2048 byte APNS payloads
- _bugfix_ Fix various memory leaks.
- _bugfix_ Fix bugs in closing connections.
- Remove support for C2DM, which was shut down by Google on October 2015.

Older releases
--------------

The release notes for older releases can be found at https://github.com/uniqush/uniqush-push/releases
