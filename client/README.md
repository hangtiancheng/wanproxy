# WANProxy — Client Dashboard

React dashboard for the wanproxy WAN optimization proxy demo. It visualizes
the live proxy fleet, runs multi-arm A/B experiments and protocol benchmarks
(HTTP / SOCKS5 / SSH), drives file transfers through selectable proxy chains,
and inspects XCodec frame composition with `tack` and the Go frame reader.

## Pages

| Route         | Page                    | Purpose                                                        |
| ------------- | ----------------------- | -------------------------------------------------------------- |
| `/`           | Overview                | Live fleet status, demo topology, codec wire/app byte ratios   |
| `/experiment` | A/B Experiment          | Multi-arm experiments with presets, warm-up curve and verdicts |
| `/files`      | File Transfers          | Upload/download through a proxy chain, generate test files     |
| `/scenarios`  | Protocol Benchmarks     | Server-side wanbench runs per scenario with wire-byte compare  |
| `/inspector`  | XCodec Stream Inspector | In-band and dictionary analysis of stored files   |

## Development

```bash
cd client  # from the repository root
pnpm install --frozen-lockfile
pnpm dev        # http://localhost:5173
```

The dashboard expects the Go server on `http://127.0.0.1:3101`
(`cd ../server && go run ./cmd/server`), which spawns the wanproxy demo
fleet and exposes the monitor/file/bench/experiment APIs. Without it, pages
render their offline states.

```bash
pnpm build      # tsc -b + vite build (vendor chunks split via codeSplitting)
pnpm lint       # ESLint without rewriting files
pnpm lint:fix   # apply available fixes
pnpm typecheck  # both TypeScript projects
pnpm test:unit  # Node tests only
pnpm check      # formatting check and full test pipeline
pnpm test       # lint, Node tests, type checking and production build
pnpm format:check
pnpm format     # rewrite sources with Prettier
pnpm preview    # serve the production build
```

`pnpm start` aliases `pnpm dev` in this package. At the repository root,
`pnpm start` launches the entire stack in the background. `pnpm fmt` writes
formatted files. The experiment page and charts load on first navigation.

Use Node.js 24.13+ and the pnpm version pinned in package.json.
The root [workspace](../README.md) owns the lockfile. Vite reads
`SERVER_PORT`, `MONITOR_PORT` and `SSH_ECHO_PORT` when starting or
building. Rebuild after changing these values. `CLIENT_PORT` defaults
to 5173 and the dev server fails if the port is occupied.

The overview polls again two seconds after a request completes. For
benchmarks, see the [server defaults and units](../server/README.md#api).
File downloads buffer a Blob in browser memory. For large files use the
content endpoint directly. The inspector scans a newly encoded copy of
the selected file. Its dictionary starts empty for each analysis.

## Reading the results

The overview calculates savings once per entry codec. The receiving proxy
uses the opposite wire direction. Negative savings indicate expansion.
Leaving the page cancels a running benchmark, experiment or analysis.
The protocol comparison includes successful measurements for the current
direction, pattern, size and seed. A/B totals include successful iterations
only. Restart keeps the disk cache by default. Select the clear option
only when you intend to discard it.

## Narrow screens

Below 768 px, use the header menu to navigate. Choosing a page closes
the drawer. File rows wrap to keep actions visible. Wide measurement
tables scroll inside their cards. The dashboard uses local loopback URLs,
so test phone widths in responsive browser mode on the demo machine.
For layout changes check all five routes at 320, 375, 430, 768 and 1280 px,
including a long filename, populated charts and an open menu.

## Theming

Colors are semantic tokens defined in `src/index.css` (`:root` / `.dark`):
`primary` (blue identity), `success` / `warning` / `info` status colors, and
`chart-1..5` for data visualization (wire-byte bars, frame composition).
Extend shadcn components by editing their `cva` variants in
`src/components/ui`, and add new ones with:

```bash
pnpm exec shadcn add <component>
```
