# uniqush-push

[![CI](https://github.com/uniqush/uniqush-push/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/uniqush/uniqush-push/actions/workflows/ci.yml)

`uniqush-push` is a free and open source push notification server. You run it
next to your application with a [Redis](https://redis.io) server, and it gives
you one REST API for sending to iOS, Android, Kindle, browsers and UnifiedPush
devices. It stores each user's devices, talks to every push service, retries
what can be retried, and removes devices the push service says are gone.

Any language with an HTTP client can use it. It is a daemon, not a library or a
hosted service.

[Homepage](https://uniqush.org) |
[Releases](https://github.com/uniqush/uniqush-push/releases) |
[API reference](docs/api.md) |
[Operations](docs/operations.md) |
[Upgrading](docs/upgrading.md) |
[Blog](https://uniqush.org/blog/)

## Supported push services

| Service | `pushservicetype` | How it has been verified |
|---|---|---|
| [FCM](https://firebase.google.com/docs/cloud-messaging/) (Android, browsers) | `fcm`, or its alias `gcm` | Delivered to a browser through Google. Delivery to an Android device has not been checked. |
| [APNs](https://developer.apple.com/documentation/usernotifications/sending-notification-requests-to-apns) (iOS) | `apns` | Tested against a simulator of Apple's documented HTTP/2 API, and error handling against Apple's sandbox. Delivery to a device has not been checked, since that needs a paid Apple account. |
| [UnifiedPush](https://unifiedpush.org/) and [Web Push](https://datatracker.ietf.org/wg/webpush/documents/) (de-Googled Android, Linux desktops, browsers) | `unifiedpush` or `webpush` | Delivered through ntfy.sh and decrypted by the [demo](examples/unifiedpush-demo). Needs no vendor account. |
| [ADM](https://developer.amazon.com/sdk/adm.html) (Kindle) | `adm` | Tested against a simulator. Not checked against Amazon. |

If you have an Apple Developer account, a
[report](https://github.com/uniqush/uniqush-push/issues) of what does or doesn't
reach a device would help.

## Quickstart with Docker

[compose.yaml](compose.yaml) runs the published image with a Redis that keeps
its data in a volume. From a checkout:

```
docker compose up -d
curl http://localhost:9898/health
```

`/health` answers `{"status":"ok","database":"ok",...}` once Redis is reachable.

To send a real push without an account anywhere, run the
[UnifiedPush demo](examples/unifiedpush-demo) (needs Go 1.26 or newer). It
subscribes an endpoint on ntfy.sh, pushes to it, then fetches the message back
and decrypts it:

```
go run ./examples/unifiedpush-demo
```

`docker compose down` stops it; add `-v` to delete the Redis volume too.

## Installing

Each [release](https://github.com/uniqush/uniqush-push/releases) has a `.deb`,
an `.rpm` and a tarball for x86-64, and a Docker image for amd64 and arm64 at
`ghcr.io/uniqush/uniqush-push`. The packages include a systemd unit but do not
start it, since it needs Redis running first:

```
sudo apt install ./uniqush-push_*_amd64.deb   # or: sudo dnf install ./uniqush-push-*.x86_64.rpm
sudo systemctl enable --now uniqush-push
```

To build from source you need Go 1.26.10, 1.27.3 or newer:

```
git clone https://github.com/uniqush/uniqush-push.git
cd uniqush-push
go build
./uniqush-push -config conf/uniqush-push.conf
```

The config file defaults to `/etc/uniqush/uniqush-push.conf`, and
[conf/uniqush-push.conf](conf/uniqush-push.conf) documents the settings. Every
subscription lives in Redis, so
[turn on persistence](docs/operations.md#redis) before relying on it.

## Sending a push

There are three calls: `/addpsp` once per app with its credentials,
`/subscribe` for each device, and `/push`.

**1. Add a push service provider.** Use the one for your platform:

```
# FCM: a Firebase service account
curl http://localhost:9898/addpsp -d service=myapp -d pushservicetype=fcm \
  -d credentialsfile=/etc/uniqush/service-account.json

# APNs: a .p8 signing key (certificates work too)
curl http://localhost:9898/addpsp -d service=myapp -d pushservicetype=apns \
  -d authkey=/etc/uniqush/AuthKey_ABCDE12345.p8 -d keyid=ABCDE12345 \
  -d teamid=TEAM123456 -d bundleid=com.example.app

# UnifiedPush: a key pair from uniqush-push -generate-vapid-keys
curl http://localhost:9898/addpsp -d service=myapp -d pushservicetype=unifiedpush \
  -d vapidpublickey=BIknD72... -d vapidprivatekey=NOHiudJ... \
  -d subscriber=admin@example.org
```

Paths are read by the server, so with Docker the file has to be mounted into the
container. For an APNs development build, add `-d sandbox=true`.

**2. Subscribe a device** with the token your app got from the platform:

```
curl http://localhost:9898/subscribe -d service=myapp -d subscriber=alice \
  -d pushservicetype=fcm -d regid=DEVICE_REGISTRATION_TOKEN
```

APNs takes `devtoken` instead of `regid`, and UnifiedPush takes `endpoint`,
`p256dh` and `auth`.

**3. Push** to all of the user's devices, on every platform:

```
curl http://localhost:9898/push -d service=myapp -d subscriber=alice -d msg=hello
```

[docs/api.md](docs/api.md) has every endpoint and parameter. For full
walkthroughs, see [docs/webpush.md](docs/webpush.md), the
[FCM demo](examples/fcm-demo) and the [Web Push demo](examples/webpush-demo).

## Security

**The API has no authentication by default.** Whoever can reach it can decide
where a service's pushes go, so it listens on `localhost:9898` only. Keep it
there, or set a bearer token or use a unix socket, as
[Authentication](docs/api.md#authentication) describes. compose.yaml has a
commented example that sets a token.

Report security problems privately, as [SECURITY.md](SECURITY.md) describes.

## Upgrading

Apple and Google have shut down the APIs that releases before 2.8.0 used, so
those releases can no longer deliver to APNs or FCM. Subscriptions survive the
upgrade, but FCM providers need new credentials;
[docs/upgrading.md](docs/upgrading.md) says what to do. To change a provider's
credentials, use `/addpsp` with `replace=true`, not `/rmpsp`.

## Contributing

Questions, bug reports and pull requests are welcome in the
[issue tracker](https://github.com/uniqush/uniqush-push/issues).
[CONTRIBUTING.md](CONTRIBUTING.md) says how to build, test and submit a change,
and [docs/design](docs/design) has design notes.
