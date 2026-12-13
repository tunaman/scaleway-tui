# scw-tui — Scaleway Terminal UI

A keyboard-driven terminal UI for managing your [Scaleway](https://www.scaleway.com) cloud resources, built with [Bubbletea](https://github.com/charmbracelet/bubbletea) and the Dracula colour theme.

```bash
  ██████  ██████ ██     ██      ████████ ██    ██ ██
 ██      ██      ██     ██         ██    ██    ██ ██
  █████  ██      ██  █  ██  ███    ██    ██    ██ ██
      ██ ██      ██ ███ ██         ██    ██    ██ ██
 ██████   ██████  ███ ███          ██     ██████  ██
```

---

## Features

- **Multi-profile support** — pick any profile from your existing `~/.config/scw/config.yaml`
- **In-TUI region switcher** — switch the active region with `g` (picker with the SDK-known regions); region-scoped services reset and refetch, the choice persists to `~/.config/scw-tui/config.json`
- **Home overview** — the landing screen: stat cards for instances, object storage (buckets), volumes, snapshots, Kubernetes, billing (month-to-date with a month-over-month delta), registry, secrets, and IPs & FIPs, plus a "needs attention" panel that flags stopped/errored servers, volumes in an error state, and clusters that are not ready; each card fills in as soon as its own service's data lands (the dashboard loads in parallel), `Enter` on a card jumps straight to that service (the snapshots card opens the Snapshots tab)
- **Instances browser** — list all servers across every zone of the region with type, IP, and state; power on, power off, and reboot (with confirmation); detail pane with volumes and IPs (private IPs of routed-IP servers are resolved live via the IPAM API)
- **Object Storage browser** — navigate buckets and folders; the bucket list shows Cockpit-approximate sizes and 30-day growth (with `S` for an exact count), and the info pane shows a 30-day size sparkline and change; upload, download one or more selected files to a local directory, create folders/buckets, and delete objects
- **Kubernetes cluster browser** — list Kapsule clusters, browse node pools (autoscaling, node type, zone, volume), scale pools (node count or autoscaling range), toggle autohealing, view nodes with status, reboot/replace nodes, and download the cluster kubeconfig to `~/.kube/scw-<cluster>.yaml`
- **Container Registry browser** — browse namespaces, images, and tags; copy pull commands
- **Secrets Manager** — create secrets, list them, browse versions, view secret content, add new versions, and update version descriptions
- **IAM browser** — read-only, organization-scoped view with tabs for Users, Applications, Groups, Policies, API keys, and Logs; filter within any tab
- **Volumes & Snapshots** — list all volumes and snapshots across every zone of the region with type, size, state, and attached server; delete snapshots or unattached volumes, and attach/detach volumes to servers (with confirmation)
- **IPs & FIPs** — list all flexible (mobility) IPs across every zone of the region with address, state, zone, and attached server; attach or move an IP to a server, detach, delete, reserve a new routed IPv4 (zone input), and copy addresses
- **Billing view** — browse monthly costs, filter by project and category, toggle a 6-month trend vs a per-category breakdown with month-over-month deltas, and export date-range to CSV
- **Copy to clipboard** — copy server/node IPs, FIP addresses, registry pull commands, secret values, S3 object keys, and API keys straight to your system clipboard via OSC 52 (supported by iTerm2, macOS Terminal, Windows Terminal, kitty, alacritty, foot, and most modern terminals)
- **Vim-style keyboard navigation** — `j/k`, `/` to filter, and single-key actions throughout
- **In-TUI help overlay** — `?` / `F1` lists the keys for the current screen (Esc / `?` / `F1` closes)

## Prerequisites

- Go 1.26+
- A Scaleway account with at least one profile configured in `~/.config/scw/config.yaml`
  (set up with `scw init` or by editing the file manually)

## Installation

```bash
git clone https://github.com/tunaman/scaleway-tui.git
cd scaleway-tui
make build
```

The binary is placed at `bin/scw-tui`.

## Usage

```bash
./bin/scw-tui
```

On first launch you will be presented with a profile picker. Select a profile and press `Enter` to connect. You then land on the **Home** overview, which summarises your resources while the first fetch completes; press `Enter` on any card to jump to that service.

The binary also accepts `-version` (print the version and exit) and `-h` / `-help` (show usage).

### Keyboard shortcuts

#### Global

| Key | Action |
| ----- | -------- |
| `j` / `↓` | Move down |
| `k` / `↑` | Move up |
| `Enter` | Select / open |
| `/` | Filter list |
| `g` | Switch region (dashboard) |
| `?` / `F1` | Show help (per-screen keys) |
| `F5` | Refresh |
| `Esc` | Back / cancel / clear filter |
| `q` | Quit |

#### Home

| Key | Action |
| ----- | -------- |
| `j` / `k` / `←` / `→` | Move the card cursor |
| `Enter` | Jump to the focused card's service |
| `Tab` | Toggle nav / content focus |
| `F5` | Refresh |

#### Instances

| Key | Action |
| ----- | -------- |
| `j` / `k` | Navigate servers |
| `/` | Filter (name, IP, zone, type, state) |
| `O` | Power on (with confirmation) |
| `S` | Power off (with confirmation) |
| `R` | Reboot (with confirmation) |
| `C` | Copy the selected server's IP to the clipboard |
| `T` | Cycle list sort: original → name → type → state → AZ (the sorted column gets a ▼) |
| `F5` | Refresh |
| `Esc` | Back / clear filter |

#### Object Storage

| Key | Action |
| ----- | -------- |
| `Tab` | Switch focus pane |
| `c` | Create bucket (dashboard) / folder (browser) |
| `u` | Upload file |
| `x` | Download selected file(s) to a local directory (asks for the path) |
| `y` | Copy (yank) the selected object's full key to the clipboard |
| `d` | Delete selected object(s) |
| `a` | Select / deselect all |
| `Space` | Toggle selection |
| `←` / `→` | Scroll name column |
| `S` | Count the selected bucket's size exactly (recursive listing; replaces the Cockpit estimate) |
| `O` | Cycle bucket list order: original → size → 30-day growth (largest first, unknowns last) |

#### Container Registry

| Key | Action |
| ----- | -------- |
| `Tab` | Switch between images and tags panes |
| `Enter` | Show pull command for selected tag |
| `C` | (in pull dialog) Copy the pull command to the clipboard |
| `Space` | Toggle tag selection |
| `A` | Select / deselect all tags |
| `D` | Delete selected tag(s) |

#### Kubernetes

| Key | Action |
| ----- | -------- |
| `Tab` | Switch between node pools and nodes panes |
| `j` / `k` | Navigate rows |
| `S` | Scale the selected pool (pools pane) — node count, or a `min-max` autoscaling range when autoscaling is on. The pool list refreshes and polls while the pool is scaling |
| `H` | Toggle autohealing on the selected pool (pools pane) |
| `R` | Reboot selected node (with confirmation) |
| `X` | Replace selected node — drain + provision a fresh one (with confirmation) |
| `K` | Save the cluster kubeconfig to `~/.kube/scw-<cluster>.yaml` (use with `KUBECONFIG=` or `--kubeconfig`) |
| `C` | Copy the selected node's public IP to the clipboard (nodes pane) |
| `F5` | Refresh |
| `Esc` | Back |

#### Billing

| Key | Action |
| ----- | -------- |
| `←` / `→` | Previous / next month |
| `B` | Toggle the chart between 6-month trend and category breakdown |
| `j` / `k` | Navigate detail rows |
| `P` | Open project picker (filter by project or all) |
| `C` | Open category picker (filter detail rows by category) |
| `E` | Open date-range picker and export to CSV |
| `F5` | Refresh |

#### Secrets Manager

| Key | Action |
| ----- | -------- |
| `C` | Create a new secret (dashboard) |
| `Enter` | View secret content for selected version |
| `C` | (in content viewer) Copy the secret value to the clipboard |
| `n` | Add a new secret version |
| `u` | Update description of selected version |

#### Volumes & Snapshots

| Key | Action |
| ----- | -------- |
| `←` / `→` | Switch between the Volumes and Snapshots tabs |
| `j` / `k` | Navigate rows |
| `/` | Filter (name, type, state, zone, server/base volume) |
| `A` | Attach the selected (unattached) volume — pick a server in the same zone |
| `X` | Detach the selected volume from its server (with confirmation) |
| `D` | Delete the selected snapshot, or an unattached volume (with confirmation) |
| `T` | Cycle the active tab's sort: original → name → size → type → state → server/base (sizes largest first; each tab keeps its own order) |
| `F5` | Refresh |
| `Esc` | Clear filter / back |

#### IPs & FIPs

| Key | Action |
| ----- | -------- |
| `j` / `k` | Navigate IPs |
| `/` | Filter (address, state, zone, server) |
| `A` | Attach / move the selected IP — pick a server in the same zone |
| `X` | Detach the selected IP from its server (with confirmation) |
| `D` | Delete the selected IP (with confirmation) |
| `R` | Reserve a new routed IPv4 (zone input; starts detached) |
| `C` | Copy the selected IP's address to the clipboard |
| `T` | Cycle list sort: original → address → state → server → zone (the sorted column gets a ▼) |
| `F5` | Refresh |
| `Esc` | Clear filter / back |

#### IAM

| Key | Action |
| ----- | -------- |
| `Enter` | Open the IAM browser (from the dashboard) |
| `←` / `→` or `Tab` / `Shift+Tab` | Switch tab (Users, Applications, Groups, Policies, API keys, Logs) |
| `j` / `k` | Navigate rows |
| `/` | Filter the active tab |
| `C` | Copy the selected API key's access key (API keys tab) |
| `F5` | Refresh all IAM data |
| `Esc` | Clear filter / back to dashboard |

## Configuration

scw-tui stores only UI preferences (last active profile + active region) in `~/.config/scw-tui/config.json`. Credentials are never duplicated — they are read exclusively from the official Scaleway config.

## Development

```bash
# Build
make build

# Test (go vet + go test)
make test

# Lint (golangci-lint + gosec + govulncheck; run `make install-tools` first)
make lint

# Clean
make clean

# Tidy dependencies
go mod tidy
```

The codebase is a single `package main` split across focused files (`main.go`, `keys.go`, `filter.go`, `util.go`, `types.go`, `config.go`, `cmd_*.go`, `view_*.go`). See [CLAUDE.md](CLAUDE.md) for an architectural overview.

## Tech stack

| Library | Purpose |
| --------- | --------- |
| [charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea) | TUI framework |
| [charmbracelet/bubbles](https://github.com/charmbracelet/bubbles) | UI components (spinner, etc.) |
| [charmbracelet/lipgloss](https://github.com/charmbracelet/lipgloss) | Terminal styling (Dracula theme) |
| [scaleway/scaleway-sdk-go](https://github.com/scaleway/scaleway-sdk-go) | Scaleway API (instances, block storage, IPAM, K8s, billing, registry, secrets, IAM) |
| [minio/minio-go](https://github.com/minio/minio-go) | S3-compatible object storage |
