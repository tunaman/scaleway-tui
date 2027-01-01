# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

```bash
# Build
make build          # go mod tidy + go build -o bin/scw-tui .
make clean          # remove bin/

# Test + lint (matches CI)
make test           # go vet ./... + go test .
make lint           # golangci-lint run + gosec ./... + govulncheck (tool versions pinned to CI in the Makefile)
make install-tools  # go install gosec (required by make lint)

# Run
./bin/scw-tui
```

Tests are table-driven where practical and cover rendering, filtering, sorting, API error handling, and key handling. Notable suites include `fuzzy_filter_test.go`, `filter_key_test.go`, `view_home_test.go`, `k8s_scale_test.go`, `list_sort_test.go`, and the existing render tests (`go test .`).

## Architecture

The codebase is a single Go package (`package main`) split across these files:

| File | Contents |
|---|---|
| `main.go` | Constants, Dracula palette, `rootModel` struct (incl. billing + org state), `Init`, `Update`, `View`, `main` |
| `types.go` | All data structs and tea message types |
| `config.go` | `tuiConfig` (incl. `cockpit_tokens`), `loadTUIConfig`, `saveTUIConfig`, `updateTUIConfig` (load-modify-save — use it so other fields aren't wiped), `buildClients` |
| `keys.go` | Central key dispatcher: `handleKey` (input overlay + per-service filter/overlay intercepts + key routing), `handleEsc`/`handleUp`/`handleDown`/`handleEnter` state dispatchers, `copyToClipboard` (OSC 52 copy via `tea.SetClipboard` + top-bar note) |
| `keys_*.go` | Per-service key handlers (`keys_picker.go` incl. `activateProfile`, `keys_dashboard.go` incl. nav + dashboard-content dispatch, `keys_s3.go`, `keys_k8s.go`, `keys_instance.go`, `keys_volumes.go`, `keys_fips.go`, `keys_billing.go`, `keys_registry.go`, `keys_secrets.go`, `keys_iam.go`, `keys_region.go`, `keys_help.go` incl. the help-overlay toggle) |
| `filter.go` | `filteredBuckets/RegistryImages/RegistryTags/RegistryNamespaces/Secrets/SecretVersions/Servers/Volumes/Snapshots/FIPs/IAM*`, `maybeCalculateSize`. Inline `/` filters use case-insensitive fuzzy subsequence matching for names/descriptions via `fuzzyMatch`/`fuzzyMatchAny` in `util.go`; IPs, revisions, API keys, resource IDs, and unresolved IAM IDs retain exact substring matching. Multi-field filters match any field independently. Instances/Volumes/Snapshots/FIPs lists also sort per `m.instSort` / `m.volSort` / `m.volSnapSort` / `m.fipSort` (`T` cycles; `sortCopy` + `cmpStr`/`cmpUintDesc` return a sorted copy — sizes largest first, empty strings last; the volume SERVER column sorts via `volumeServerName` so block volumes sort as displayed; name sorts use `volumeDisplayName`) |
| `util.go` | `panelBox`, `padRight`, `renderVScrollBar`, `formatBytes`, `formatEuroShort`, `parentPrefix`, `expandHome`, `safeRelPath`, `prevMonth`, `nextMonth`, `moneyToFloat`, `min`, `max`, `fuzzyMatch`/`fuzzyMatchAny`, `highlightMatch`, `stripANSI`, `truncateToWidth`, `tildePath` |
| `cmd_cockpit.go` | Approximate bucket sizes from Cockpit: `fetchCockpitBucketSizes` (Scaleway metrics data source via `ListDataSources`, auto-created `read_only_metrics` token stored in config.json per project/region, recreated once on 401/403), `queryBucketUsage`/`queryCockpitVector` (Prometheus HTTP API, `X-Token` header), `applyCockpitSizes` (`cockpitSizesMsg` handler; keeps `m.cockpitURL`/`m.cockpitToken` for later queries), `cockpitGrowthQuery` (30-day size change per bucket, `offset 30d`; best-effort), 30-day trend: `fetchBucketTrend` (`query_range`, `trendPoints` samples), `maybeFetchTrend`, `applyBucketTrend` (cached in `m.bucketTrends`, failures too; cleared on F5/region switch), `trendDelta`, `sparkline`, `formatBytesDelta`, `formatBytesShort` (1-decimal, up to TB) + `formatSize`/`formatGrowth` (list column cells) |
| `cmd_home.go` | `fetchHomeBilling` + `monthTotal` — current/previous-month totals for the Home billing card; failures arrive as `homeBillingMsg{ok:false}` rather than `errMsg` |
| `cmd_s3.go` | `fetchData`, `fetchFIPsForLoad`, `calculateSize`, `fetchBucketContents`, `createBucket/Folder`, `uploadFile`, `downloadFiles` (multi-file, `.part` temp + rename), `deleteEntries`, `progressReader` |
| `cmd_instance.go` | `listServersAllZones` (all zones × all states of the region), `serverFromSDK` (collects `ipamIPIDs` from `PrivateNics`), `fetchServers`, `powerServer`, `pollServersAfterDelay`, `regionZones`, `fetchServerPrivateIP` + `selectedServerPrivateIPCmd` (lazy IPAM private-IP resolution) |
| `cmd_volumes.go` | `listVolumesAllZones` + `listZoneVolumes` (all zones × **both** the Instance API (local `l_ssd`/scratch) and the Block API (`sbs_*`), project-filtered, merged; a zone fails only when all four sub-fetches fail), `volumeFromSDK`/`snapshotFromSDK` + `blockVolumeFromSDK`/`blockSnapshotFromSDK` (block rows carry the attached server as a `References` ID only), `isBlockVolume`, `hasTransientVolume` (poll trigger; block + legacy states + ref attaching/detaching), `fetchVolumes` (partial failures ride along in `volumesMsg.err`), `pollVolumesAfterDelay`, `deleteSnapshot`/`deleteVolume` (Block API for `sbs_*`, Instance API for legacy), `attachVolume`/`detachVolume` (Instance API only — the Block API has no attach/detach) |
| `cmd_fips.go` | Flexible-IP (FIP) ops, all on the Instance API: `listZoneFIPs` (per zone × `{Detached: false, true}` — the API demands exactly one of those filters and a detached IP can answer both, so results are deduped by ID; project-filtered, paginated) + `listFIPsAllZones` (partial failures ride along), `fetchFIPs`/`pollFIPsAfterDelay`/`hasTransientFIP` (`pending` state), `attachFIP`/`detachFIP` (`UpdateIP.Server` — target ID to attach/move, null to detach), `deleteFIP` (`DeleteIP`), `createFIP` (`CreateIP`, routed IPv4, starts detached), `fipFromSDK` (the attached server rides along as a `ServerSummary`, so no lazy name resolution) |
| `cmd_k8s.go` | `fetchNodePools` (annotates each pool with node-type stock via `fetchServerTypesAvailability`), `fetchNodes`, `rebootNode`, `replaceNode`, pool mutations — `scalePool` (`UpdatePool.Size`, autoscaling off), `scalePoolRange` (`UpdatePool.MinSize/MaxSize`, autoscaling on — the fixed size is managed by the autoscaler), `togglePoolAutohealing` — plus `hasTransientPool`/`pollPoolsAfterDelay` (3s pool-list polling while a pool is `scaling`/`upgrading`/`deleting`), `fetchKubeConfig` + `saveKubeConfig` (raw YAML via `GetClusterKubeConfig`, written 0600 to `~/.kube/scw-<cluster>.yaml`) |
| `cmd_registry.go` | `fetchRegistryImages/Tags`, `deleteRegistryTags` |
| `cmd_billing.go` | `fetchBillingOverview`, `fetchConsumptionDetail` (aggregates by category+product), `exportBillingCSV` (date-range, project-filtered) |
| `cmd_secrets.go` | `fetchSecretVersions`, `accessSecretVersion`, `createSecretVersion`, `updateSecretVersionDesc` |
| `cmd_iam.go` | `fetchIAM` — loads all six IAM lists (users, applications, groups, policies, API keys, logs) org-scoped in one command (paginated; logs capped at `iamLogsCap`) |
| `view_k8s.go` | `drawK8sBrowser`, `renderK8sPoolPane` (incl. STOCK column), `renderK8sNodePane`, `renderK8sRebootConfirm/ReplaceConfirm` (warn when the pool's node type is scarce or out of stock) |
| `view_picker.go` | `drawProfilePicker` |
| `view_dashboard.go` | `drawDashboard`, `renderTopBar/StatusBar/Nav/Content`, `renderServers/ServerDetail` (Instances, incl. power-action confirm dialog), `renderBuckets/Clusters/Registry/Secrets/BillingPreview` |
| `view_home.go` | `renderHome`, `homeCardTargets`/`homeCards`, `homeCardMove`/`homeEnterKey`, `renderHomeAttention`; the nine-card overview and its per-service `*Loaded` flags |
| `view_region.go` | `renderRegionPicker` — SDK-known region list, active-region checkmark, cursor and hints |
| `view_volumes.go` | `renderVolumes` (volumes/snapshots tabs + detail), `renderVolumeTabStrip`, `volumeDisplayName`, `renderVolumeDetail`/`renderSnapshotDetail`, `volumeStateColor`, `renderVolumeConfirm` (delete/attach/detach), `renderVolumeAttachOverlay` + `attachServersInZone` (server picker for the volume's zone) |
| `view_fips.go` | `renderFIPs` (list + IP INFO detail), `fipStateColor` (attached green / detached blue / pending yellow / error red), `renderFIPDetail`, `renderFIPConfirm` (detach/attach/delete), `renderFIPAttachOverlay` + `fipAttachServersInZone` (server picker for the IP's zone) |
| `view_input.go` | `renderInputOverlay` — shared input dialog for all input modes |
| `view_help.go` | `renderHelp` — help overlay (`?` / F1); per-screen key rows by current screen context |
| `view_s3.go` | `drawObjectBrowser`, browser render helpers, `renderConfirmDialog/UploadProgress/DownloadProgress` |
| `view_registry.go` | `drawRegistryBrowser`, `renderRegistryVersionPane`, `registryPullCommand` (shared by pull overlay + copy action), tag action/delete overlays |
| `view_secrets.go` | `drawSecretsBrowser`, `renderSecretVersionDetailPane`, `renderSecretContentOverlay` |
| `view_billing.go` | `drawBilling`, `renderBillingChart/Detail/TopBar/StatusBar`, `renderBillingProjectOverlay`, `renderBillingExportOverlay` |
| `view_iam.go` | `drawIAMBrowser`, `renderIAMTabStrip`, `iamTabContent` (per-tab columns), `renderIAMPreview` (dashboard pane), `iamResolveName` |

### Framework & Libraries
- **Bubbletea** (charmbracelet) — MVU pattern: `Init` / `Update` / `View`
- **Lipgloss** — terminal styling with the Dracula color palette (defined at top of `main.go`)
- **Bubbles** — spinner widget
- **minio-go** — S3-compatible object storage operations
- **scaleway-sdk-go** — Scaleway APIs (K8s, instance stock, billing, account, registry, secrets, IAM)

### State Machine
The entire UI state lives in the `rootModel` struct. Navigation is driven by two sets of `iota` constants:

- `state` constants (`stateProfilePicker`, `stateDashboard`, `stateObjectBrowser`, `stateK8sBrowser`, `stateRegistryBrowser`, `stateSecretsBrowser`, `stateBilling`, `stateIAMBrowser`) — which screen is shown
- `service` constants (`serviceHome`, `serviceInstance`, `serviceObjectStorage`, `serviceK8s`, `serviceBilling`, `serviceRegistry`, `serviceSecrets`, `serviceIAM`, `serviceVolumes`, `serviceFIPs`) — which service the dashboard cursor is on

The Home overview (`serviceHome`) is the dashboard landing pane. `homeCardTargets` defines nine cards — Instances, Object Storage, Volumes, Snapshots, Kubernetes, Billing, Registry, Secrets, and IPs & FIPs — and `homeCards()` builds them in the same order. Each card has its own `*Loaded` flag, so it fills in as soon as that service’s fetch lands instead of waiting for the whole dashboard. Billing uses the separate `homeBillingMsg` fetch; its failure is carried by `ok=false` and does not block the other cards. `Enter` jumps to the focused card’s service, with the Snapshots card selecting the Snapshots tab. `renderHomeAttention` lists stopped/errored/locked servers, errored volumes, and clusters that are not ready.

The IAM browser (`stateIAMBrowser`) is read-only and organization-scoped. It has six sub-tabs selected by `m.iamTab` (`iamTabUsers` … `iamTabLogs`); `←/→` and `Tab/Shift+Tab` switch tabs, `/` filters the active tab. All six lists are fetched once (cached via `m.iamLoaded`) and everything after is client-side. Principals/bearers/actors are resolved to display names via the `m.iamNames` ID→name map built in the `iamDataMsg` handler.

The Instances service (`serviceInstance`) is a dashboard-level view only — no dedicated `state` constant. It renders a server list + SERVER INFO detail pane (`renderServers`) with power actions (`O`/`S`/`R`) that set `m.instConfirmAction` and show a confirm dialog; after a successful action the list refetches and polls every 3s while any server is `starting`/`stopping` (`serverPollTickMsg`). `T` cycles the list sort (name → type → state → AZ; `instanceSortKey`, blocked while a power-action confirm is open).

The Volumes & Snapshots service (`serviceVolumes`) is also dashboard-level only. It renders a list pane + detail pane (`renderVolumes`); the list pane has a Volumes / Snapshots tab strip (`renderVolumeTabStrip`, IAM-style pills with counts) and `←`/`→` switch tabs (`m.volFocus` 0 = volumes, 1 = snapshots) with per-tab cursors. (`Tab` stays the dashboard nav/content focus toggle.) Names are displayed via `volumeDisplayName`, which drops the Kapsule CSI cluster-ID prefix before `pvc-`; the filter still matches the full name. The detail pane deliberately has no Server line (long server names overflowed it) — the SERVER column in the list shows it. Data loads eagerly in `fetchData` (like servers) and `F5` refetches via `fetchVolumes`. `sbs_*` volumes/snapshots come from the **Block Storage API** (Scaleway removed them from the Instance API), merged with the legacy Instance-API local/scratch lists per zone; for block volumes the attached server is known only by ID (volume `References`), so its name is resolved from the server list at render time via `volumeServerName`. Fetch failures (partial or total) land in `m.volFetchErr` and are shown in the pane + top bar instead of a bare "no volumes found". Actions (snapshot creation was deliberately removed; snapshots are view/delete only): `A` opens the attach server picker (servers in the volume's zone only), `X` detaches, `D` deletes (snapshots always; volumes only when unattached) — all mutating actions go through `m.volConfirmAction` + `renderVolumeConfirm` first. The list polls every 3s while `hasTransientVolume` is true (snapshotting/attaching/resizing/... states). `T` cycles the active tab's sort — Volumes: name → size → type → state → server; Snapshots: name → size → type → state → base (`volumeSortKey`; each tab keeps its own `m.volSort`/`m.volSnapSort`, blocked while a confirm dialog is open).

The IPs & FIPs service (`serviceFIPs`) is also dashboard-level only. It renders a list pane + detail pane (`renderFIPs`): every flexible (mobility) IP of the project across all zones of the region, from the Instance API's `ListIPs` (per zone × `{Detached: false, true}` — see `cmd_fips.go`; project-filtered like the other lists). Columns: ADDRESS / STATE / ZONE / SERVER. Unlike block volumes, the attached server rides along as a `ServerSummary` (ID + name) on every IP, so no lazy name resolution is needed. `T` cycles the sort (address → state → server → zone; `fipSortKey`, blocked while a confirm dialog is open). Actions: `A` opens the attach/move server picker (`m.fipAttachOverlay`, servers in the IP's zone only) → `UpdateIP.Server` set to the picked ID (attaches a detached IP, moves an attached one); `X` detaches (`UpdateIP.Server` null); `D` deletes (`DeleteIP`); all three go through `m.fipConfirmAction` + `renderFIPConfirm` first. `R` reserves a new routed-IPv4 IP via a zone input (`inputModeFipZone`, validated against `regionZones`) — it starts detached, attach it with `A`. `C` copies the address. The list polls every 3s while any IP is `pending` (`hasTransientFIP` → `fipPollTickMsg`). Fetch failures land in `m.fipFetchErr` and show in the pane instead of a bare "no IPs found".

The K8s browser (`stateK8sBrowser`) shows a pools pane + nodes pane (`Tab` toggles). Pool mutations: `S` (pools pane) opens the scale input (`inputModeK8sScale`) prefilled with the current size — or the current `min-max` range when the pool has autoscaling enabled, since the autoscaler owns `Size` then (`parsePoolRange` validates `min<=max`); `H` toggles autohealing directly (a config toggle, no confirm dialog) — both go through `UpdatePool` and land in `k8sPoolUpdatedMsg` (top-bar note + pool-list refetch). Scaling shrinks the pool by draining/deleting nodes; the pool list polls every 3s (`k8sPoolPollTickMsg`) while any pool is `scaling`/`upgrading`/`deleting`. There is no per-pool maintenance mode or node-type change in the K8s API (`UpdatePool` cannot change `NodeType`; that would require recreating the pool).

**Private IPs (IPAM):** modern routed-IP servers carry no private address on the NIC — only `ipam_ip_ids` (collected into `instanceServer.ipamIPIDs` by `serverFromSDK`). The address is resolved lazily via the IPAM API: `selectedServerPrivateIPCmd()` fires `fetchServerPrivateIP` for the currently selected server (first IPv4 of its NIC IPs) when it isn't already cached in `m.privateIPs` or in flight (`m.privateIPLoadingID`). It is triggered on initial dashboard load, after a server refetch (`serversMsg`), and on every cursor move in the Instances list. The detail pane shows the resolved address, a faint "Resolving…" while in flight, or "—" otherwise. Best-effort: a lookup failure just leaves "—".

`View()` dispatches to a `draw*()` function based on the current `state`. `handleKey()` is the central keyboard dispatcher; it delegates to `handleUp()`, `handleDown()`, `handleEnter()`, `handleEsc()` which each contain state-specific logic.

### Async I/O Pattern
All blocking work (API calls, file uploads) uses `tea.Cmd` closures that return custom message types:
- `clientsReadyMsg` — profile selected and clients built; starts the dashboard load and the parallel Home billing fetch
- `projectsMsg`, `clustersMsg`, `loadServersMsg`, `loadVolumesMsg`, `loadFIPsMsg`, `bucketsMsg`, `registryMsg`, `secretsMsg` — per-service dashboard load results. Each handler decrements `pendingLoads`; the last one runs `finishDashboardLoad()`
- `homeBillingMsg` — Home’s current/previous-month totals; `ok=false` reports failure without an `errMsg`
- `billingOverviewMsg` / `billingExportDoneMsg` — Billing overview data and CSV export completion
- `cockpitSizesMsg` — Cockpit usage for every bucket (`object_storage_bucket_usage_bytes_total` / `object_storage_bucket_objects_total`, refreshed ~hourly). Fired from `finishDashboardLoad()`; while `m.cockpitState == cockpitPending`, `maybeCalculateSize` holds back the exact count. Buckets with a Cockpit value are marked `sizeApprox` and skip the exact count; on any Cockpit failure (or a bucket missing from the metrics) the exact recursive count (`sizeMsg`) runs as before. `S` on the Object Storage dashboard forces an exact count (`bucketExactSizeKey`). The same message carries each bucket's 30-day growth (`bucket.growth30d`/`hasGrowth`), shown with the bucket size as the SIZE and GROWTH 30D columns in `renderBuckets` (hidden without Cockpit or on narrow terminals); `O` cycles `m.bucketSort` (`bucketSortKey`: none → `bucketSortSize` → `bucketSortGrowth`), which makes `filteredBuckets` return a sorted copy (largest first, unknown last; the active column's header gets ▼)
- `bucketTrendMsg` — one bucket's 30-day size history from Cockpit; `maybeCalculateSize` (run on every bucket selection) also fires `maybeFetchTrend`. Rendered by `renderBucketTrend` (sparkline + 7d/30d change) in the bucket info pane, only when Cockpit is in use
- `bucketContentsMsg` — S3 directory listing
- `uploadProgressMsg` — streamed upload progress
- `downloadProgressMsg` — streamed download progress (per-file byte counts + i/N file counter; `done` carries the status-bar summary)
- `k8sNodePoolsMsg` — node pools loaded for a cluster. On the **initial open** it resets cursor/focus/nodes and fetches nodes for the first pool; on a **refresh** (after a pool mutation) it keeps the cursor, focus and nodes pane (clamping the cursor into the list), then polls again while any pool is transient or refetches the selected pool's nodes once settled
- `k8sNodesMsg` — nodes loaded for a pool
- `k8sNodeRebootedMsg` — node reboot confirmed
- `k8sPoolUpdatedMsg` — pool mutation (scale / autohealing toggle) accepted; flashes `note` in the top bar and refetches the pool list
- `k8sPoolPollTickMsg` — periodic pool-list refresh while a pool is scaling
- `kubeConfigMsg` — cluster kubeconfig saved; carries the path, which the handler flashes in the top bar (`K` in the K8s browser). Not copied via OSC 52: a full kubeconfig exceeds what most terminals accept in a clipboard sequence
- `serversMsg` — Instances list loaded (all zones × states of the active region)
- `serverActionDoneMsg` — power action accepted; triggers `fetchServers()`
- `serverPollTickMsg` — periodic refresh while a server is starting/stopping
- `serverPrivateIPMsg` — one server's IPAM-resolved private IP ("" when none found)
- `volumesMsg` — volumes + snapshots lists loaded (all zones of the region); `err` is non-nil when a sub-fetch failed (lists then carry the partial results, or are nil on total failure, in which case the last known data stays on screen and the error shows in the pane/top bar)
- `volumePollTickMsg` — periodic refresh while a volume/snapshot is in a transient state
- `snapshotDeletedMsg` / `volumeDeletedMsg` / `volumeAttachedMsg` / `volumeDetachedMsg` — action done; all trigger a `fetchVolumes()` refetch
- `loadFIPsMsg` / `fipsMsg` — the IPs & FIPs list (dashboard load cycle vs the polling/refetch path); `err` is non-nil when a (sub-)fetch failed (the list then carries whatever succeeded, or stays nil on total failure)
- `fipPollTickMsg` — periodic refresh while an IP is `pending`
- `fipCreatedMsg` / `fipDeletedMsg` / `fipAttachDoneMsg` — reserve/delete/attach-or-detach done; all trigger a `fetchFIPs()` refetch
- `iamDataMsg` — all six IAM lists loaded (sets `stateIAMBrowser`, builds the ID→name map)
- `clipboardNoteClearedMsg` — clears the "Copied → clipboard" top-bar note after `clipboardNoteDuration`
- `errMsg` — any async error

Upload progress uses a global `teaProgram` variable to `Send()` messages from a background goroutine via the `progressReader` wrapper type.

### Clipboard (OSC 52)
Copy actions call `m.copyToClipboard(text)` (keys.go), which batches `tea.SetClipboard(text)` (Bubbletea v2's built-in OSC 52 command — the framework writes the escape sequence to the TTY itself) with a 2s `tea.Tick` that clears `m.clipboardNote`. The note ("✓ Copied → clipboard") is rendered in the top bar's right section (renderTopBar). Copy hotkeys: `C` in Instances (server IP), K8s nodes pane (node IP), IAM API-keys tab (access key), registry pull dialog, and secret content viewer; `Y` in the object browser (object key). Terminals without OSC 52 support simply ignore the sequence.

### Overlays
Overlays are rendered conditionally in `View()` on top of the base content using boolean flags:
- `m.input.active` — text input dialog (`view_input.go`); covers all `inputMode` variants
- `m.upload.active` — upload progress bar (`view_s3.go`)
- `m.download.active` — download progress bar (`view_s3.go`); `X` in the object browser asks for a destination dir via `inputModeDownload`
- `m.showConfirm` — S3 delete confirmation (`view_s3.go`)
- `m.regTagActionOverlay` — registry pull-command dialog (`view_registry.go`)
- `m.regConfirmDeleteTags` — registry tag delete confirmation (`view_registry.go`)
- `m.secShowContent` — secrets version content viewer (`view_secrets.go`)
- `m.k8sConfirmReboot` — node reboot confirmation dialog (`view_k8s.go`); `R` key
- `m.instConfirmAction != instActionNone` — server power-action confirmation dialog (`view_dashboard.go`); `O`/`S`/`R` keys
- `m.billingProjectOverlay` — billing project picker (`view_billing.go`); `p/P` key
- `m.billingExportOverlay` — billing CSV export date-range picker (`view_billing.go`); `e/E` key
- `m.volConfirmAction != volActionNone` — volume/snapshot delete/attach/detach confirmation (`view_volumes.go`); `D`/`X`/`A` keys
- `m.volAttachOverlay` — attach server picker, servers in the volume's zone (`view_volumes.go`); `A` key
- `m.fipConfirmAction != fipActionNone` — IP detach/attach/delete confirmation (`view_fips.go`); `X`/`A`/`D` keys
- `m.fipAttachOverlay` — attach server picker, servers in the IP's zone (`view_fips.go`); `A` key
- `m.regionPickerOverlay` — region picker (`view_region.go`); `g` key (dashboard). Switching rebuilds the S3 client and resets/refetches all region-scoped state; Billing/IAM (org-scoped) are left untouched. The choice persists in `~/.config/scw-tui/config.json` (`active_region`).
- `m.helpOverlay` — help overlay (`view_help.go`); `?` / `F1` opens (toggles), `Esc` / `?` / `F1` closes, `ctrl+c` quits. Rendered in `View()` on top of whatever base view is active; rows mirror the per-screen tables in README.md.

### Client Initialization
`buildClients()` constructs both `scwClient` and `minioClient` from a named Scaleway profile loaded via `scw.LoadConfig()`. The effective region is `resolveRegion()` (saved `active_region` → profile `default_region` → `nl-ams`); the S3 client is built for that region via `buildS3Client()` (region-scoped endpoint), while the Scaleway client is region-agnostic (region passed per call via `m.region()`). Clients are stored in `rootModel` and captured by closure in async commands.

### Styling
All colors are Dracula palette constants defined near the top of `main.go`. Do not introduce new colors without explicit user approval.

**Selected/highlighted list rows must be rendered as plain (uncolored) text.** When a row is wrapped in a `Background(colBg3)` style, any inline ANSI color reset baked into the row string (per-cell `Foreground(...).Render(...)`, `highlightMatch`, etc.) turns the background off partway across, so the highlight stops short of the right edge. Build cursor rows from plain strings so the background spans the full width — either assemble a separate uncolored `plainRowStr` (see `renderClusters`/`renderRegistry` in `view_dashboard.go`) or strip codes from an already-colored row with `stripANSI` (`util.go`, used by `view_iam.go`). Non-selected rows keep their per-column colors.

### Navigation
Vim-style throughout: `j`/`k` to move, `/` to filter, `Enter` to select, `Esc` to go back, `q` to quit.

## Key Constraints

1. Use `rootModel` for all state — no new state managers
2. Async I/O via `tea.Cmd` returning typed messages
3. Use `teaProgram.Send()` only for background goroutines (upload progress); prefer `tea.Cmd` otherwise
4. S3 ops via minio-go; Scaleway resources via scaleway-sdk-go
5. Wrap all async errors in `errMsg`
