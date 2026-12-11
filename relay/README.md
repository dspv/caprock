# relay — access from anywhere, on your own Cloudflare or server

The relay is where a phone (or another Caprock) and a Caprock machine meet
when they are not on the same network ([ADR-058](../.ai/08-decisions.md)).
The machine dials out to the relay and waits; a phone dials the same relay
naming the machine; the relay splices the two and forwards bytes. Everything
it forwards is Noise ciphertext between the phone and the machine. It holds
no secret of either, cannot read or alter what it carries, and stores
nothing.

Two implementations speak the same wire:

- **This folder** — a Cloudflare Worker, one Durable Object per machine id,
  on the Workers Free plan (`src/index.ts`).
- **`caprock remote relay`** — the reference implementation in one binary
  (`internal/remote/relaysrv`), for any server.

The wire is `internal/remote/wire.go`; a change to it lands in both, and the
known-answer vectors below pin its bytes.

Anyone may run their own: Caprock's hosted relay is one instance of this
code, with nothing in it the self-hosted one lacks.

## Deploy on your Cloudflare account

You need a Cloudflare account (the Free plan is enough) and Node 20 or later.
Nothing in what you deploy names Caprock's hostname or account.

```bash
cd relay
npm ci
npm run typecheck
npx wrangler login                       # your own account
npx wrangler deploy --env selfhost       # → https://caprock-relay.<your-subdomain>.workers.dev
curl https://caprock-relay.<your-subdomain>.workers.dev/healthz   # ok
```

`--env selfhost` matters: the top level of `wrangler.toml` is Caprock's own
deployment and names `relay.caprock.dev`, which your account cannot claim.
The `selfhost` environment sets `routes = []` so it inherits no hostname.

**Your own domain.** In `wrangler.toml`, under `[env.selfhost]`, replace
`routes = []` with

```toml
routes = [{ pattern = "relay.example.com", custom_domain = true }]
```

for a zone on your account, and deploy again. **Another Worker name:**
change `name` under `[env.selfhost]`.

**Configuration.** There is none beyond `wrangler.toml`: no secrets, no
variables, no storage, no KV. The Durable Object class `Machine` (SQLite
backed, as the Free plan requires) only holds open sockets. The limits are
constants at the top of `src/index.ts`: 32 phones per machine, 64 KiB + 5
bytes per message, a machine unheard for 75 s is treated as gone. The
Worker waits at most 5 s for a machine's object to answer a connection
(`MACHINE_ANSWER_MS` in `src/forward.ts`) and answers `503` itself after
that.

**Logs.** `wrangler.toml` turns on Workers Logs with per-request lines off
(`invocation_logs = false`); the `selfhost` environment inherits that. The
Worker writes a line only when a machine's object did not answer within
5 s, answered after that (its socket is then closed), or failed — the event,
whether a machine or a phone asked, the milliseconds it took, and for a
failure the error's name and message with anything shaped like a host id
replaced by `<id>`. The line names no host id, address or byte of what is
carried; what Cloudflare attaches to an event on its own (the request that
triggered it) is what it already sees of every request it serves. Read
them in the Cloudflare dashboard under the Worker's Logs; to turn them off,
set `enabled = false` under `[observability]`.

**Tests:** `npm test` (Node 22 or later) runs `test/forward.test.ts` on a
clock the test moves, with no Workers runtime.

**Try it locally first:**

```bash
npx wrangler dev --local --port 8788
caprock remote on --relay ws://127.0.0.1:8788
```

## Run it as one binary

```bash
caprock remote relay --addr 127.0.0.1:8787
```

Put TLS in front of it (Caddy, nginx, a load balancer) so machines and
phones reach it as `wss://`. It logs to stderr and keeps nothing on disk.

## Point a Caprock at your relay

On the machine:

```bash
caprock remote on --relay wss://relay.example.com
caprock remote            # access from anywhere: online
caprock pair              # the QR a phone scans now names your relay
```

The setting is remembered across restarts (`relay` in
`<data_dir>/remote.json`); `caprock remote on` with no `--relay` keeps the
one set. The same is `POST /v1/pair/remote {"on":true,"relay":"wss://…"}` on
the daemon's loopback API. The phone needs no setting: the pairing link
carries the relay (`r=`), so a phone paired through your relay keeps using
it. Phones paired through another relay pair again.

**The phone's page** is a separate, optional static site. Caprock's own,
`https://m.caprock.dev`, works with any relay, because the relay comes from
the link. To serve your own: `cd ui && npx vite build --mode remote`, then
`cd relay/m && npx wrangler deploy --env selfhost` (or copy `ui/dist-remote/`
to any https host), and `caprock remote on --app https://your-page`. The
iOS app opens only `m.caprock.dev` links as universal links; a link to your
own page opens in the browser.

## The protocol

### Endpoints

- `GET /healthz` → `200 ok`.
- `GET /v1/host/<host id>` — WebSocket. The machine's one connection.
- `GET /v1/c/<host id>` — WebSocket. One per phone.
- Anything else is `404`; a non-WebSocket request to the two paths is `426`;
  a host id that is not 32 bytes of base64url is `400`.
- `503` with `Retry-After: 1` on either WebSocket path: the machine's
  Durable Object did not answer within 5 s, or failed. A client retries it
  like any failed dial: the daemon after 1 s, doubling to 10 s; the phone on
  its own backoff. It never means the machine or the phone is unknown. The
  binary (`internal/remote/relaysrv`) holds every machine in one process
  and has no such wait, so it never answers `503`.

The **host id** is the machine's Ed25519 public key, base64url without
padding (43 characters). It is self-certifying: a relay needs no account or
database to know who may register it.

### The machine's side: framing

Every binary WebSocket message between the relay and the machine is one
frame:

```text
kind (1 byte) | conn (uint32, big-endian) | payload
```

- `0x10` CHALLENGE, relay → machine, conn 0, payload 32 random bytes: sent
  as soon as the machine connects.
- `0x11` PROOF, machine → relay, conn 0, payload a 64-byte Ed25519
  signature, by the host id's key, over
  `"caprock-relay-host-v1\x00" || host id (its 43 ASCII characters) || nonce`.
  A bad proof closes the socket with 1008.
- `0x12` READY, relay → machine, conn 0, no payload: the id is registered.
  A machine that connects again replaces the old connection (closed with
  4409) and every phone of the old one is closed (4404).
- `0x01` OPEN, relay → machine, conn n: phone n connected.
- `0x02` DATA, both ways, conn n, payload one message from or to phone n.
- `0x03` CLOSE, both ways, conn n: phone n is gone, or drop it.

The relay numbers phones; the Worker picks a random non-zero 32-bit number
no current phone has, the binary counts up. A machine must not assume
either.

### The phone's side

One WebSocket per phone at `/v1/c/<host id>`. Each binary message is passed
to the machine as one DATA frame, untouched, and each DATA payload from the
machine comes back as one binary message. No machine registered (or one
unheard for 75 s) closes the phone with **4404**; more than 32 phones with
1013; a message over 65,540 bytes with 1009.

### Keepalive

The text message `ping` is answered `pong`, either way round. The machine
pings every 25 s. On Cloudflare the runtime answers it without waking the
Durable Object, so an idle machine costs no duration.

### End-to-end encryption (what the relay cannot see)

Inside each phone's DATA stream the phone and the machine run
**`Noise_NK_25519_AESGCM_SHA256`** (Noise Protocol Framework, revision 34)
with the prologue **`caprock-remote-v1`**:

- The machine's **static X25519 key** is pinned by the phone from the
  pairing link (`k=`), never learnt from the relay, so a relay — ours or
  anyone's — cannot stand in the middle.
- The handshake is two messages: the phone's first carries the payload
  `{"v":1}` (Hello), the machine's answer `{"v":1,"version":…,"name":…}`
  (Welcome). Each Noise message is at most 65,535 bytes, ciphertext and tag
  included.
- After it, every message is AES-256-GCM under the handshake's keys, the
  nonce being four zero bytes and a 64-bit big-endian counter. A message
  that fails to authenticate drops the phone.
- Inside the channel, frames of `kind (1) | stream id (uint32) | body` carry
  HTTP requests and WebSockets onto the machine's own loopback API
  (`internal/remote/proto.go`, `ui/src/remote/transport.ts`); the phone
  then pairs with the one-time code (`c=`) and uses a device token like any
  paired device. Another Caprock connecting as a computer also signs the
  handshake hash with its own Ed25519 key (`internal/remote/prove.go`).

**What the relay sees:** which host ids are connected; when each phone
connects and disconnects, and its IP address (as any server does); the size
and timing of every message. **What it never sees:** a request, an answer,
a session, a token, a command, the pairing code or the device token — all
of it is inside the Noise channel. **What it logs** is less than what it
sees: only the failures listed under *Logs* above, and no line names a
host id.

### The pairing link

```text
<app>/#/pair?c=<code>&h=<host id>&k=<static key>&n=<name>&r=<relay url>
```

`h` and `k` are base64url without padding; `r` is the relay's `wss://` URL;
`c` is a six-digit one-time code (five minutes); `n` is the machine's name,
at most 24 characters. Everything is after the `#`, so none of it reaches
the page's server.

### Known-answer vectors

Another relay, machine or phone checks itself against these before it talks
to a real one:

- [`testdata/remote/relay-vector.json`](../testdata/remote/relay-vector.json)
  — a fixed host key, its host id, a challenge, the exact proof message and
  signature, every frame kind's bytes, and a pairing link. Held by
  `TestRelayVector` (`internal/remote/relay_vector_test.go`).
- [`testdata/remote/noise-vector.json`](../testdata/remote/noise-vector.json)
  — one NK handshake with fixed keys and two transport messages each way.
  Held by `TestNoiseVector` in Go and `ui/src/remote/noise.test.ts` in
  TypeScript, so both ends produce the same bytes.

Ed25519 signatures are deterministic, so a correct implementation
reproduces `signature` exactly from `host_seed` and `proof_message`.

### Compatibility

The frame kinds above are never renumbered or reused, and a side ignores a
frame kind it does not know. A change that cannot be made that way changes
the proof context (`caprock-relay-host-v1`) or the Noise prologue
(`caprock-remote-v1`), and is announced in [CHANGELOG.md](../CHANGELOG.md)
with the deprecation period of [ADR-116](../.ai/08-decisions.md). The wider
integration guide is [docs/building-on-caprock.md](../docs/building-on-caprock.md).

## Caprock's own deployment

`npx wrangler deploy` (top level of `wrangler.toml`) serves
`relay.caprock.dev`; `relay/m`'s top level serves `m.caprock.dev` from the
build of `ui/dist-remote/`. Both need `wrangler login` to Caprock's account.
