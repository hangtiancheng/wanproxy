# server — Go server for the wanproxy demo

Go server for the WANProxy demo, built on
[`yukino_http`](https://github.com/hangtiancheng/yukino.go/tree/main/libs/yukino_http).
The server manages these components.

1. spawns the **wanproxy demo fleet** (single daemon, 10 proxy listeners)
   plus an in-process **SSH echo server**,
2. serves the HTTP API for the client dashboard on `127.0.0.1:3101`,
3. runs server-side benchmarks (`wanbench`) through the proxy chains,
4. tears everything down on SIGINT/SIGTERM.

## Run

```bash
cd server
go run ./cmd/server          # or run make server from the repository root
```

First start builds `wanproxy/bin/{wanproxy,tack,xcdump}` via `make build`
if missing, generates a demo-only SSH host key, and renders
`demo/wanproxy.example.json` into `data/wanproxy.json`.

When running the server directly, `PORT` takes priority over `SERVER_PORT`.
The other environment settings are `SERVER_PORT` (3101), `MONITOR_PORT` (9901),
`SSH_ECHO_PORT` (8349), `SERVER_ROOT`.

## Ports

| Port               | Role                                                                  |
| ------------------ | --------------------------------------------------------------------- |
| 3101               | server HTTP API + benchmark origin (origin for HTTP and SOCKS scenarios) |
| 9901               | wanproxy monitor (`/status` JSON)                                     |
| 8310               | TCP passthrough proxy (no codec — control baseline)                   |
| 8311 → 8351        | zlib compression chain (zlib-a → zlib-b)                              |
| 8312 → 8352        | XCodec dedup chain (xcodec-a → xcodec-b)                              |
| 8320 → 8321        | WAN optimization chain (wan-a → wan-b, XCodec + zlib)                 |
| 8330               | SOCKS5 CONNECT proxy                                                  |
| 8340 → 8341 → 8349 | SSH chain (ssh-a → ssh-b → in-process SSH echo)                       |

## API

| Method & path                                   | Purpose                                                                                       |
| ----------------------------------------------- | --------------------------------------------------------------------------------------------- |
| `GET /api/files`                                | list stored files                                                                             |
| `POST /api/files/generate`                      | deterministic test file `{name,size,pattern,seed}`                                        |
| `POST /api/files/upload?name=`                  | streamed `application/octet-stream` upload                                                    |
| `GET /api/files/:id/content`                    | download, HTTP Range (206) supported                                                          |
| `DELETE /api/files/:id`                         | remove file                                                                                   |
| `GET /api/monitor/status`                       | proxied daemon fleet status                                                                   |
| `GET /api/monitor/scenarios`                    | scenario catalog (alias `/api/bench/scenarios`)                                               |
| `POST /api/bench/run`                           | single scenario benchmark `{scenario,direction,pattern,size,seed}`                            |
| `POST /api/bench/experiment`                    | multi-arm A/B experiment (below)                                                              |
| `POST /api/bench/sink`, `GET /api/bench/source` | raw upload/download endpoints used by the benchmark runner                                    |
| `POST /api/daemon/restart`                      | `{clearCache}` — restart the fleet; `true` also wipes `data/wanproxy.xcache` for a cold start |
| `POST /api/tools/analyze`                       | analyze `{fileId}` with tack and the XCodec frame reader                                        |

Benchmarks, experiments and fleet restarts share one lock. Overlap returns
`409 Conflict`. The API accepts local HTTP browser origins. Keep the server
and its data directory private.

Send JSON objects up to 64 KiB. Unknown fields and trailing input return
400. Generation and restart allow an empty body. By default generation
creates `test-mixed.bin` with 16 MiB and seed 42. Restart preserves the
disk cache unless `clearCache` is true. Missing files or scenarios return
404. File creation returns 201 with metadata and deletion returns 204.
A monitor failure returns 502. Errors generally include an `error` string.
Uploads and benchmark sinks accept raw bodies
up to 4 GiB. Generated files require 1 byte to 4 GiB. Downloads support suffix,
open and bounded ranges. An unsatisfiable range returns 416.
The source requires `size` from 0 to 4 GiB and accepts optional `pattern`
and `seed` query parameters. The sink returns `bytes` and `sha256`. Exceeding
the raw transfer limit returns 413. The limit applies to individual
requests. There is no aggregate storage quota.

From `server/` with the API running, try the following commands.

```sh
curl -fsS -H 'Content-Type: application/json' -d '{"scenario":"wan-chain","size":1048576,"pattern":"repeat"}' http://127.0.0.1:3101/api/bench/run
go run ./cmd/wanbench gen -pattern text -size 4096 -out sample.log
go run ./cmd/wanbench run -scenario http -base http://127.0.0.1:3101
```

For a single run or experiment choose 1 byte to 1 GiB (default 16 MiB),
a seed in 0..2147483647 (default 42), and a pattern (default `mixed`).
Directions are `upload`, `download` and `roundtrip`. The default is
`roundtrip` for a run and `download` for an experiment. SSH echoes the
payload in both directions. Use roundtrip to compare SSH with HTTP.
Inspect `ok` and `error` even on HTTP 200. Throughput uses the requested
payload size in MiB divided by elapsed seconds, including both legs for
a roundtrip in the elapsed time. The timer excludes local verification
of the expected digest. Each HTTP run uses a fresh connection pool and
may reuse one connection within a roundtrip. Counter deltas include
protocol traffic at the measured codec boundary. A missing snapshot
or decreasing counter makes the measurement unavailable.

The scenario IDs are `direct`, `passthrough`, `zlib-chain`, `xcodec-chain`,
`wan-chain`, `socks` and `ssh-chain`. Disconnecting cancels active benchmark
transfers and stops subsequent iterations. Analysis also cancels its
active `tack` subprocess when the request ends.

### A/B experiments

`POST /api/bench/experiment`:

```json
{
  "arms": ["direct", "wan-chain"],
  "baseline": "direct",
  "direction": "download",
  "pattern": "mixed",
  "size": 16777216,
  "seed": 42,
  "iterations": 5,
  "isolateArms": true
}
```

- Supply 1 to 8 distinct scenario IDs and 1 to 20 iterations (default 3).
  The baseline defaults to the first ID and must be selected. Each arm
  repeats its deterministic input and checks the SHA-256 result.
- Wire bytes come from the wanproxy codec counters (monitor). Arms without a
  codec (`direct`, `passthrough`, `socks`) report `wire = app = size ×
multiplier` (multiplier is 2 for `roundtrip`, else 1).
- `isolateArms` (default **true**) gives arm _i_ the seed
  `(seed + i × 7919) mod 2³¹`. This varies input across arms. Shared
  cache entries may still match, especially with text. Use `false` for
  identical bytes across arms. To start cold, restart with `clearCache`
  before running the experiment. This deletes the demo disk cache.
- Failed iterations remain visible. Only successful iterations contribute
  to totals. Comparisons require complete results on both sides.
- The report aggregates per-arm totals (mean/median, throughput, wire/app
  bytes) and per-arm verdicts vs the baseline (wire reduction %, bytes
  saved, throughput speedup, time saved).

### Payload patterns

| Pattern  | Content                                                  |
| -------- | -------------------------------------------------------- |
| `mixed`  | 70% duplicate 4 KiB blocks + 30% pseudo-random (VM image) |
| `repeat` | one 4 KiB block repeated (maximum dedup)                  |
| `text`   | compressible log stream with repeating runs              |
| `random` | pure pseudo-random (incompressible honesty check)        |

The generator initializes Go's `math/rand/v2.ChaCha8` with the seed encoded
as a little-endian 64-bit integer followed by 24 zero bytes. File generation,
the CLI and the HTTP runner agree across read sizes. Short text samples can
contain only fixed vocabulary. Regenerate older LCG fixtures before comparing
digests. That generator repeated its random output after 16 MiB.

## Layout

```
cmd/server      main: daemon + services + yukino_http app
cmd/wanbench    standalone benchmark CLI (same runner as the API)
cmd/stack       cross-platform demo orchestrator used by the top-level Makefile
internal/paths  repo/port resolution (SERVER_ROOT, data/, ports)
internal/daemon fleet lifecycle: build bins, host key, config render,
                spawn wanproxy, SSH echo, Restart(clearCache)
internal/files  file storage + metadata (data/files, data/files.json)
internal/monitor daemon /status proxy + codec counter extraction
internal/bench  wanbench runner (HTTP/SOCKS/SSH drivers)
internal/benchsvc single-flight bench service + experiment orchestration
internal/payload  deterministic pattern generators (mixed/repeat/text/random)
internal/tools  tack and streaming frame analysis of stored files
internal/server yukino_http routes + CORS/logging middleware
```

Runtime state lives in `data/` (files, config, host key, XCDFS disk cache,
`server.log`). Back up `files.json` together with `files/` while stopped.
A malformed index prevents startup. Restore it before restarting.
Analysis creates a temporary directory per request, encodes once in-band
and twice with a persistent dictionary, and scans the in-band frames.
The second dictionary measurement reuses the first pass. Both dictionary
passes need the same external dictionary, so their output sizes exclude
dictionary storage. Temporary analysis files are removed on return.
Set `SERVER_ROOT` to the server directory containing `demo/` with the proxy
module in a sibling `wanproxy/` directory. Background launcher logs and
PID files stay in the workspace's `server/data/` directory.

## Test

```bash
go build ./... && go vet ./... && go test ./...
```

SSH benchmarks pin the demo host key by default. Set
`SSH_PEER_HOST_KEY_FINGERPRINT` to the trusted OpenSSH SHA256 fingerprint
when benchmarking an external SSH proxy. The generated daemon configuration
includes the pins for both SSH hops.
