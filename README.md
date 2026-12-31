# WANProxy

WANProxy is a Go TCP, UDP, SOCKS and SSH proxy with XCodec deduplication,
zlib compression and memory or disk caches. The optional local demo runs ten
listeners and a React dashboard for measuring transfer costs.

- [Proxy and tools](wanproxy/README.md) covers configuration, deployment, limits and offline tools.
- [Demo server](server/README.md) documents the API, benchmark methodology, ports and stored data.
- [Dashboard](client/README.md) describes the five pages, frontend commands and theme.

## Run the local demo

Use Go 1.27.4 or newer, Node.js 24.13 or newer, pnpm 12.29.0 and GNU Make.
For a pnpm-only workflow, use the root scripts below.
Run these commands at the repository root.

```sh
make install
make dev
```

Open <http://localhost:5173>. Stop the foreground processes with Ctrl+C.
Alternatively run `pnpm setup` and `pnpm dev`. For the proxy alone,
run `make -C wanproxy build` and supply a JSON configuration to
`wanproxy/bin/wanproxy -c`. The proxy needs no Node installation.

Keep the demo on a trusted local machine. It has no user authentication.
The API can write files and reset the demo cache. Use disposable test data
and leave space for the 1 GiB cache, uploaded files and analysis intermediates.

## Commands

| Make target                          | Action                                                                                             |
| ------------------------------------ | -------------------------------------------------------------------------------------------------- |
| `help`                               | Show commands and selected ports                                                                   |
| `install`                            | Install the locked pnpm workspace and build the Go executables                                     |
| `dev`, `server`, `client`            | Start both processes or a single component in the foreground                                       |
| `start`, `stop`, `restart`, `status` | Manage background processes using PID files in `server/data/pids/`                                 |
| `logs`, `open`                       | Follow background logs or open the dashboard                                                       |
| `build`, `build-go`, `build-client`  | Produce `wanproxy/bin/`, `server/bin/` and `client/dist/` or build one side                        |
| `test`, `test-go`, `test-client`     | Run Go vet and tests, frontend lint, unit tests and the production build                           |
| `race`, `e2e`, `schema`              | Run race detection, proxy integration tests or configuration validation                            |
| `lint`, `format`                     | Check Go and client sources or rewrite their formatting                                            |
| `typecheck`, `test-unit`, `preview`  | Check the schema test and dashboard TypeScript, run dashboard unit tests or serve the built client |
| `vet`, `format-check`                | Run Go vet or check Go and client formatting without rewriting                                     |
| `check`                              | Run test, schema, race and format checks                                                           |
| `clean`                              | Remove build products while retaining data and dependencies                                        |

Run `make help` to see the selected ports. Bare `make` runs the foreground demo.
`make all` builds it. Make and pnpm both support `up`, `down`, `ps`, `backend`,
`frontend`, `fmt` and `verify` as aliases for `start`, `stop`, `status`, `server`,
`client`, `format` and `check`. Background start waits for each new HTTP
listener. A running PID is reused, so use `restart` to apply changed ports.

Run a named script with `pnpm <name>`. The installation script is `setup`
(`make setup` also works). Use `format:check` and `test:unit` for the two
hyphenated Make targets. The root package also provides `build:go`,
`build:client`, `test:go`, `test:client`, `test:e2e` and `test:race`.

The root lockfile covers both packages. Go commands use
the two modules in `go.work`, for example
`go test ./server/... ./wanproxy/...`. Race detection needs a supported
platform and C compiler. After `pnpm install --frozen-lockfile`, run
`make schema` or `pnpm schema` to type-check and run
[`schema_test.ts`](wanproxy/config/schema_test.ts) with Node.js and Ajv.
The tests cover Draft 2020-12, all examples and both fixture directories.

## Configuration and checks

```sh
make dev CLIENT_PORT=5174 SERVER_PORT=3102 MONITOR_PORT=9902 SSH_ECHO_PORT=8359
```

The defaults are 5173, 3101, 9901 and 8349 respectively. Use distinct ports
outside the [fixed listener map](server/README.md#ports). Pass the same
overrides to separately launched components and to the client build.
If startup fails, inspect `server/data/server.log` and `server/data/client.log`
for background runs. Check the default API and fleet with the following commands.

```sh
curl -f http://127.0.0.1:3101/
curl -f http://127.0.0.1:3101/api/monitor/status
```

For a reproducible comparison choose the same payload seed across arms,
record the cache state and avoid concurrent file transfers. Codec counters
measure traffic at a codec boundary. The demo estimates bytes for routes
without counters. See the [experiment notes](server/README.md#ab-experiments).

## Troubleshooting

- If Go reports assembler errors in `runtime/cgo`, compare `go env GOARCH CC`
  with the target of the C compiler. For example, on Linux ARM64 with a
  native GCC, run `GOARCH=arm64 CGO_ENABLED=1 CC=gcc make check`.
- Run `make build-client` before `make preview`. Serve the API separately
  with `make server`. The compiled client connects to loopback on the
  browser's machine.
- If the monitor is unavailable, inspect the server log for a port
  conflict, host key error or an occupied cache volume. Stop the owning
  process before reopening a disk cache. `make clean` leaves runtime data
  intact.
