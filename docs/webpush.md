# UnifiedPush and Web Push

[UnifiedPush](https://unifiedpush.org/) is a decentralized push standard: the
user picks the push provider rather than the app developer, and it works on
devices with no Google services at all. Its application-server side is plain
Web Push - [RFC 8030](https://www.rfc-editor.org/rfc/rfc8030) delivery,
[RFC 8291](https://www.rfc-editor.org/rfc/rfc8291) `aes128gcm` payload
encryption and [RFC 8292](https://www.rfc-editor.org/rfc/rfc8292) VAPID
authentication - so the same backend also drives browser Web Push.

It is registered under two names, `webpush` and `unifiedpush`. They behave
identically; pick one per service and stay with it, since the name is part of a
subscription's identity in the database.

Unlike the other backends, this one needs no vendor account and no certificate.

## Setup

**1. Generate a VAPID key pair.** These identify your server to push providers.
Some providers reject registrations without them.

```
$ uniqush-push -generate-vapid-keys
vapidpublickey=BIknD72EXwC1CC5WamGPDn4YbTV7o6yE_zMNNJO2xNMGyy4sz6egSmwFhH8lxllQqvqInrkqyKwnuy1Q1vmkevk
vapidprivatekey=NOHiudJNUw6IEf0SN0jYTascVt68R0sQJxMWSbVRWM4
```

With the Docker quickstart, that is
`docker compose run --rm --no-deps uniqush-push -generate-vapid-keys`.

**2. Create the push service provider.** `subscriber` is the VAPID contact: a
bare email address, a `mailto:` URI or an `https:` URL.

```
curl http://localhost:9898/addpsp \
  -d service=myservice \
  -d pushservicetype=unifiedpush \
  -d vapidpublickey=BIknD72... \
  -d vapidprivatekey=NOHiudJ... \
  -d subscriber=admin@example.org
```

**3. Subscribe a device.** The app's UnifiedPush connector library, or the
browser's `PushSubscription`, produces all three values; your app just forwards
them to your server.

```
curl http://localhost:9898/subscribe \
  -d service=myservice \
  -d subscriber=alice \
  -d pushservicetype=unifiedpush \
  --data-urlencode 'endpoint=https://ntfy.sh/up...?up=1' \
  -d p256dh=BNcRdreALRFXTkOO... \
  -d auth=tBHItJI5svbpez7KI4CCXg
```

**4. Push.** Payload fields are JSON-encoded and delivered encrypted; the app on
the device decrypts them. Pass `uniqush.payload.webpush` instead to send a raw
body verbatim.

```
curl http://localhost:9898/push -d service=myservice -d subscriber=alice -d msg=hello
```

By default uniqush refuses to push to private addresses. To use a push server on
your own network, see
[Where pushes may go](operations.md#where-pushes-may-go).

## Message size

Every message is padded to fill one RFC 8188 record, so the POST body is the
same size whatever the payload: a wakeup ping and a full notification are
indistinguishable on the wire. `record_size` sets it, in the `[webpush]` or
`[unifiedpush]` section.

The default is 4096, the largest UnifiedPush permits, which puts the payload
ceiling at 3993 bytes and matches what every other application server emits.
That last part matters more than it sounds: google/tink's `apps-webpush`
requires the record size in the header to *equal* the 4096 it expects and
rejects anything smaller, so a smaller record is unreadable to clients built on
it. UnifiedPush's own connector carries a patched fork and is fine from 3.0.4
onwards.

Setting `record_size=2048` halves egress, which is worth it for a server sending
mostly wakeup pings to clients you control. It also halves the payload ceiling,
to 1945 bytes.
