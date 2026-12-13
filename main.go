package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/minio/minio-go/v7"
	"github.com/scaleway/scaleway-sdk-go/scw"
)

// ─────────────────────────────────────────────
// Constants
// ─────────────────────────────────────────────

const (
	stateProfilePicker = iota
	stateDashboard
	stateObjectBrowser
	stateBilling
	stateRegistryBrowser
	stateSecretsBrowser
	stateK8sBrowser
	stateIAMBrowser
)

// pickerAction is what Enter triggers on the profile picker's action buttons.
const (
	pickerActionConnect = iota
	pickerActionQuit
	pickerActionCount
)

const (
	focusNav = iota
	focusContent
)

const (
	serviceHome = iota
	serviceInstance
	serviceObjectStorage
	serviceK8s
	serviceBilling
	serviceRegistry
	serviceSecrets
	serviceIAM
	serviceVolumes
	serviceFIPs
	serviceCount
)

const (
	navWidth        = 22
	detailPaneWidth = 36
	topBarHeight    = 3
	statusBarHeight = 1
	listRowOverhead = 4 // top-border(1) + header(1) + divider(1) + bottom-border(1)
)

// version is set at build time via -ldflags "-X main.version=<tag>".
var version = "dev"

// ─────────────────────────────────────────────
// Dracula palette
// ─────────────────────────────────────────────

var (
	colBg      = lipgloss.Color("#282a36")
	colBg2     = lipgloss.Color("#1e1f29")
	colBg3     = lipgloss.Color("#383a4a")
	colFg      = lipgloss.Color("#f8f8f2")
	colComment = lipgloss.Color("#6272a4")
	colRed     = lipgloss.Color("#ff5555")
	colGreen   = lipgloss.Color("#50fa7b")
	colYellow  = lipgloss.Color("#f1fa8c")
	colBlue    = lipgloss.Color("#8be9fd")
	colPurple  = lipgloss.Color("#bd93f9")
	colBorder  = lipgloss.Color("#44475a")

	// teaProgram is set once before p.Run() and used by upload goroutines to
	// call Send() from outside the Bubbletea event loop.
	teaProgram *tea.Program
)

// ─────────────────────────────────────────────
// Logo
// ─────────────────────────────────────────────

const logo = `
 ██████╗   ██████╗  ██╗    ██╗    ████████╗██╗   ██╗██╗
██╔════╝  ██╔════╝  ██║    ██║       ██╔══╝██║   ██║██║
╚█████╗   ██║       ██║ █╗ ██║       ██║   ██║   ██║██║
 ╚════██╗ ██║       ██║███╗██║       ██║   ██║   ██║██║
 ██████╔╝ ╚██████╗  ╚███╔███╔╝       ██║   ╚██████╔╝██║
 ╚═════╝   ╚═════╝   ╚══╝╚══╝        ╚═╝    ╚═════╝ ╚═╝`

// ─────────────────────────────────────────────
// Model
// ─────────────────────────────────────────────

type rootModel struct {
	// UI state
	state         int
	focus         int
	showDropdown  bool
	dropdownIndex int
	pickerAction  int // which action button is highlighted on the picker
	loading       bool
	err           error

	// Profile picker state
	profileNames  []string
	profileCursor int
	scwCfg        *scw.Config

	// Active profile info (displayed in top bar / status bar)
	activeProfileName string
	activeRegion      string
	savedRegion       string // last-used region from ~/.config/scw-tui/config.json

	// Region picker overlay state (region switcher)
	regionPickerOverlay bool
	regionPickerCursor  int

	// Help overlay state
	helpOverlay bool

	// Dashboard selection state
	activeService   int
	bucketCursor    int
	bucketScrollY   int    // top row index of the visible viewport
	bucketScrollX   int    // horizontal character offset for name column
	bucketFilter    string // live filter string (empty = show all)
	bucketFiltering bool   // true while the user is typing a filter
	clusterCursor   int
	prevBucketSel   int

	// Cockpit bucket sizes (cmd_cockpit.go). While a fetch is pending the
	// exact (recursive listing) size calculation is held back; buckets that
	// got a Cockpit size skip it unless the user asks with S.
	cockpitState       int    // cockpitIdle / cockpitPending / cockpitDone
	cockpitErr         error  // why Cockpit sizes are unavailable (nil = fine)
	bucketExactLoading string // bucket whose exact size is being counted on request
	cockpitURL         string // metrics data source URL (set once sizes loaded)
	cockpitToken       string // query token for cockpitURL
	bucketTrends       map[string]bucketTrend
	bucketTrendLoading string // bucket whose 30-day trend is being fetched
	bucketSort         int    // O cycles: bucketSortNone / bucketSortSize / bucketSortGrowth

	// K8s browser state (stateK8sBrowser)
	k8sBrowserCluster     cluster
	k8sBrowserNodePools   []nodePool
	k8sBrowserNodes       []k8sNode
	k8sBrowserFocus       int // 0 = pool list, 1 = node list
	k8sBrowserPoolCursor  int
	k8sBrowserPoolScrollY int
	k8sBrowserNodeCursor  int
	k8sBrowserNodeScrollY int
	k8sNodesLoading       bool
	k8sConfirmReboot      bool
	k8sRebootNodeID       string
	k8sRebootNodeName     string
	k8sConfirmReplace     bool
	k8sReplaceNodeID      string
	k8sReplaceNodeName    string
	project               string
	projectID             string

	// Data
	buckets            []bucket
	clusters           []cluster
	projects           []projectItem
	registryNamespaces []registryNamespace
	servers            []instanceServer

	// Per-service fetch failures. A listing error never replaces the dashboard
	// with the error pane; it is shown in the owning pane (and the top bar) and
	// the last known good list stays on screen. volFetchErr lives with the
	// volumes state below.
	clusterFetchErr error
	bucketFetchErr  error
	serverFetchErr  error

	// Home overview (landing pane) state. Each *Loaded flag flips true when
	// that service's fetch lands successfully, so a card shows real numbers as
	// soon as its own data arrives instead of every card waiting on the slowest
	// service. A flag is left untouched on a fetch error: it stays false on the
	// initial load (the card keeps its … placeholder rather than claiming zero)
	// and stays true on a refresh (the card keeps the last known good numbers).
	// homeBilling* come from the org-scoped homeBillingMsg.
	serversLoaded      bool
	bucketsLoaded      bool
	volumesLoaded      bool
	clustersLoaded     bool
	registryLoaded     bool
	secretsLoaded      bool
	fipsLoaded         bool
	homeCardCursor     int
	homeBillingCurrent float64
	homeBillingPrev    float64
	homeBillingLoaded  bool
	homeBillingOK      bool

	// pendingLoads counts the per-service fetches still in flight for the
	// current dashboard load cycle. fetchData arms it to loadServiceCount; each
	// per-service handler decrements it and the last one (0) runs the shared
	// load-finished coordination. See finishDashboardLoad.
	pendingLoads int

	// Instances (dashboard) state
	instCursor            int
	instScrollY           int
	instFilter            string
	instFiltering         bool
	instSort              int // instSortNone / Name / Type / State / AZ (T cycles)
	instConfirmAction     int // instActionNone / PowerOn / PowerOff / Reboot
	instConfirmServerID   string
	instConfirmServerName string
	instConfirmServerZone string
	// privateIPs caches resolved private NIC IPs (IPAM) for routed-IP servers,
	// keyed by server ID. privateIPLoadingID is the server whose private IP is
	// currently being resolved ("" = none in flight).
	privateIPs         map[string]string
	privateIPLoadingID string

	// Registry state
	registryCursor    int
	registryScrollY   int
	registryFilter    string
	registryFiltering bool

	// Registry browser state (stateRegistryBrowser)
	regBrowserNamespace     registryNamespace
	regBrowserImages        []registryImage
	regBrowserCursor        int
	regBrowserScrollY       int
	regBrowserFilter        string
	regBrowserFiltering     bool
	regBrowserFocus         int // 0 = images pane, 1 = versions pane
	regBrowserTagCursor     int
	regBrowserTagScrollY    int
	regTagActionOverlay     bool
	regTagsLoading          bool
	regTagFilter            string
	regTagFiltering         bool
	regTagSelected          map[string]bool // selected tag names in current image
	regConfirmDeleteTags    bool
	regConfirmTagsToDelete  []registryTag
	regConfirmDeleteImgID   string
	regConfirmDeleteImgName string

	// Object browser state (stateObjectBrowser)
	browserBucket   string
	browserPrefix   string // current path prefix, e.g. "folder/subfolder/"
	browserEntries  []bucketEntry
	browserCursor   int
	browserScrollY  int
	browserScrollX  int
	browserSelected map[string]bool // selected entry fullKeys

	// Delete confirmation overlay (shown on top of stateObjectBrowser)
	showConfirm  bool
	confirmItems []bucketEntry // items queued for deletion

	// Input overlay — used for bucket/folder/upload creation
	input struct {
		active bool
		mode   inputMode
		value  string // current text being typed
		cursor int    // rune index of the insert cursor
		errStr string // inline error (e.g. "name already exists")
	}

	// Upload progress overlay
	upload struct {
		active    bool
		filename  string
		bytesRead int64
		total     int64
	}

	// Download progress overlay
	download struct {
		active    bool
		filename  string
		bytesRead int64
		total     int64
		fileNum   int
		fileTotal int
	}
	downloadTargets []bucketEntry // file(s) queued for the pending download
	downloadMsg     string        // "Downloaded N file(s) → dir" shown in the status bar

	// Secrets (dashboard)
	secrets         []secretItem
	secretCursor    int
	secretScrollY   int
	secretFilter    string
	secretFiltering bool

	// Secrets browser state (stateSecretsBrowser)
	secBrowserSecret     secretItem
	secBrowserVersions   []secretVersion
	secBrowserCursor     int
	secBrowserScrollY    int
	secBrowserFilter     string
	secBrowserFiltering  bool
	secShowContent       bool
	secContent           string
	secContentRevision   uint32
	secConfirmDelete     bool
	secConfirmDeleteID   string
	secConfirmDeleteName string

	// IAM browser state (stateIAMBrowser) — read-only, org-scoped
	iamTab          int // iamTabUsers .. iamTabLogs
	iamUsers        []iamUser
	iamApplications []iamApplication
	iamGroups       []iamGroup
	iamPolicies     []iamPolicy
	iamAPIKeys      []iamAPIKey
	iamLogs         []iamLog
	iamLoaded       bool
	iamCursor       int
	iamScrollY      int
	iamFilter       string
	iamFiltering    bool
	iamNames        map[string]string // IAM resource ID → display name (users/apps/groups)

	// Volumes & snapshots (dashboard) state
	volumes              []volumeItem
	snapshots            []snapshotItem
	volFetchErr          error // last volume/snapshot fetch failure, shown in the pane
	volFocus             int   // 0 = volumes pane, 1 = snapshots pane
	volCursor            int
	volScrollY           int
	volSnapCursor        int
	volSnapScrollY       int
	volFilter            string
	volFiltering         bool
	volSort              int // volSortNone / Name / Size / Type / State / Server (T cycles, Volumes tab)
	volSnapSort          int // volSnapSortNone / Name / Size / Type / State / Base (T cycles, Snapshots tab)
	volConfirmAction     int // volActionNone / DeleteVolume / DeleteSnapshot / Attach / Detach
	volConfirmID         string
	volConfirmName       string
	volConfirmServerID   string
	volConfirmServerName string
	volAttachOverlay     bool
	volAttachCursor      int
	volAttachVolume      volumeItem // volume awaiting a server pick for attach

	// IPs & FIPs (dashboard) state
	fips                 []fipItem
	fipFetchErr          error // last IP fetch failure, shown in the pane
	fipCursor            int
	fipScrollY           int
	fipFilter            string
	fipFiltering         bool
	fipSort              int // fipSortNone / Address / State / Server / Zone (T cycles)
	fipConfirmAction     int // fipActionNone / Delete / Attach / Detach
	fipConfirmID         string
	fipConfirmAddr       string
	fipConfirmServerID   string
	fipConfirmServerName string
	fipAttachOverlay     bool
	fipAttachCursor      int
	fipAttachIP          fipItem // IP awaiting a server pick for attach

	// Clients (nil until a profile is activated)
	minioClient    *minio.Client
	scwClient      *scw.Client
	organizationID string // default org from active profile, used for billing

	// Billing state (stateBilling)
	billingMonths          []billingMonth
	billingDetail          []billingConsumptionRow
	billingPeriod          string // "YYYY-MM" currently shown
	billingCursor          int    // row cursor in detail table
	billingScrollY         int
	billingExportMsg       string // confirmation message to show
	billingExportOverlay   bool
	billingExportFrom      string  // "YYYY-MM"
	billingExportTo        string  // "YYYY-MM"
	billingExportField     int     // 0 = from focused, 1 = to focused
	billingCurrentDiscount float64 // discount for the currently displayed detail period
	billingProjectIdx      int     // 0 = all (org level), 1..n = m.projects[idx-1]
	billingProjectOverlay  bool    // project picker overlay visible
	billingProjectCursor   int     // cursor inside the overlay list

	// Billing category filter (C): "" = all categories, else only detail rows
	// whose category matches. The full detail list is kept; filtering happens
	// at render via filteredBillingDetail.
	billingCategoryFilter  string
	billingCategoryOverlay bool // category picker overlay visible
	billingCategoryCursor  int  // cursor inside the category overlay list

	// billingChartView selects the left billing panel: billingChartTrend (the
	// 6-month total bar chart) or billingChartBreakdown (per-category shares +
	// month-over-month deltas). Toggled with B.
	billingChartView int

	// Clipboard feedback (OSC 52 copy via tea.SetClipboard)
	clipboardNote string // "Copied → clipboard" flash shown in the top bar

	// Widgets
	spin spinner.Model

	// Terminal size
	width, height int
}

// ─────────────────────────────────────────────
// Init
// ─────────────────────────────────────────────

func (m rootModel) Init() tea.Cmd {
	return m.spin.Tick
}

// ─────────────────────────────────────────────
// Update
// ─────────────────────────────────────────────

func (m rootModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case clientsReadyMsg:
		m.loading = false
		m.scwClient = msg.scwClient
		m.minioClient = msg.minioClient
		m.activeProfileName = msg.profileName
		m.activeRegion = msg.region
		// Seed projectID from the profile so we never need ListProjects.
		m.projectID = msg.defaultProjectID
		if msg.defaultProjectID != "" {
			m.project = msg.defaultProjectID // replaced with a real name once we have it
		}
		m.organizationID = msg.defaultOrganizationID
		m.state = stateDashboard
		m.loading = true
		// Fresh session: reset the Home card placeholders and clear any
		// per-service fetch errors from the previous one.
		m.serversLoaded = false
		m.bucketsLoaded = false
		m.volumesLoaded = false
		m.clustersLoaded = false
		m.registryLoaded = false
		m.secretsLoaded = false
		m.fipsLoaded = false
		m.clusterFetchErr = nil
		m.bucketFetchErr = nil
		m.serverFetchErr = nil
		m.volFetchErr = nil
		m.fipFetchErr = nil
		return m, tea.Batch(m.spin.Tick, m.fetchData(), m.fetchHomeBilling())

	case uploadProgressMsg:
		if msg.done {
			m.upload.active = false
			m.loading = true
			return m, tea.Batch(m.spin.Tick, m.fetchBucketContents(m.browserBucket, m.browserPrefix))
		}
		m.upload.active = true
		m.upload.filename = msg.filename
		m.upload.bytesRead = msg.bytesRead
		m.upload.total = msg.total
		return m, nil

	case downloadProgressMsg:
		m.download.active = true
		m.download.filename = msg.filename
		m.download.bytesRead = msg.bytesRead
		m.download.total = msg.total
		m.download.fileNum = msg.fileNum
		m.download.fileTotal = msg.fileTotal
		if msg.done {
			m.download.active = false
			m.downloadMsg = msg.summary
			m.downloadTargets = nil
		}
		return m, nil

	case clipboardNoteClearedMsg:
		m.clipboardNote = ""
		return m, nil

	case errMsg:
		m.loading = false
		m.k8sNodesLoading = false // a failed node fetch would otherwise spin forever
		m.regTagsLoading = false
		m.upload.active = false // clear progress overlay if upload failed
		m.download.active = false
		m.downloadTargets = nil
		m.err = msg.err
		return m, nil

	case createDoneMsg:
		m.loading = true
		if msg.isBucket {
			return m, tea.Batch(m.spin.Tick, m.fetchData())
		}
		return m, tea.Batch(m.spin.Tick, m.fetchBucketContents(msg.bucket, msg.prefix))

	case deleteMsg:
		m.loading = true
		m.browserSelected = make(map[string]bool)
		return m, tea.Batch(m.spin.Tick, m.fetchBucketContents(msg.bucket, msg.prefix))

	case registryImagesMsg:
		m.loading = false
		m.regBrowserNamespace = msg.namespace
		m.regBrowserImages = msg.images
		m.regBrowserCursor = 0
		m.regBrowserScrollY = 0
		m.regBrowserFocus = 0
		m.regBrowserTagCursor = 0
		m.regBrowserTagScrollY = 0
		m.regTagActionOverlay = false
		m.regConfirmDeleteTags = false
		m.regTagSelected = nil
		m.regTagFilter = ""
		m.regTagFiltering = false
		m.state = stateRegistryBrowser
		// Kick off tag fetch for the first image immediately.
		if len(msg.images) > 0 {
			m.regTagsLoading = true
			return m, m.fetchRegistryTags(msg.images[0])
		}
		return m, nil

	case registryTagsMsg:
		m.regTagsLoading = false
		for i := range m.regBrowserImages {
			if m.regBrowserImages[i].id == msg.imageID {
				m.regBrowserImages[i].tags = msg.tags
				break
			}
		}
		return m, nil

	case registryImageDeletedMsg:
		m.loading = false
		// Remove deleted image from the list by name (cursor points to it).
		visible := m.filteredRegistryImages()
		if len(visible) > 0 && m.regBrowserCursor < len(visible) {
			target := visible[m.regBrowserCursor].id
			for i, img := range m.regBrowserImages {
				if img.id == target {
					m.regBrowserImages = append(m.regBrowserImages[:i], m.regBrowserImages[i+1:]...)
					break
				}
			}
		}
		if m.regBrowserCursor >= len(m.regBrowserImages) {
			m.regBrowserCursor = max(0, len(m.regBrowserImages)-1)
		}
		m.regBrowserTagCursor = 0
		m.regBrowserTagScrollY = 0
		return m, nil

	case registryTagsDeletedMsg:
		m.loading = false
		for i := range m.regBrowserImages {
			if m.regBrowserImages[i].id != msg.imageID {
				continue
			}
			deleted := make(map[string]bool, len(msg.tagNames))
			for _, n := range msg.tagNames {
				deleted[n] = true
			}
			var remaining []registryTag
			for _, t := range m.regBrowserImages[i].tags {
				if !deleted[t.name] {
					remaining = append(remaining, t)
				}
			}
			m.regBrowserImages[i].tags = remaining
			if m.regBrowserTagCursor >= len(remaining) {
				m.regBrowserTagCursor = max(0, len(remaining)-1)
			}
			break
		}
		m.regTagSelected = nil
		return m, nil

	case k8sNodePoolsMsg:
		m.loading = false
		// A refresh (after a pool update) keeps the cursor, focus and nodes
		// pane; only the initial open resets them.
		refresh := m.state == stateK8sBrowser
		m.k8sBrowserCluster = msg.cluster
		m.k8sBrowserNodePools = msg.nodePools
		if !refresh {
			m.k8sBrowserNodes = nil
			m.k8sBrowserFocus = 0
			m.k8sBrowserPoolCursor = 0
			m.k8sBrowserPoolScrollY = 0
			m.k8sBrowserNodeCursor = 0
			m.k8sBrowserNodeScrollY = 0
			m.k8sConfirmReboot = false
			m.state = stateK8sBrowser
			// Immediately fetch nodes for the first pool if present.
			if len(msg.nodePools) > 0 {
				m.k8sNodesLoading = true
				return m, m.fetchNodes(msg.cluster, msg.nodePools[0].id)
			}
			return m, nil
		}
		// Clamp the cursor/scroll into the (possibly shorter) pool list.
		if m.k8sBrowserPoolCursor >= len(msg.nodePools) {
			m.k8sBrowserPoolCursor = max(0, len(msg.nodePools)-1)
		}
		if m.k8sBrowserPoolScrollY >= len(msg.nodePools) {
			m.k8sBrowserPoolScrollY = max(0, len(msg.nodePools)-1)
		}
		// Keep polling while any pool is still transitioning.
		if hasTransientPool(msg.nodePools) {
			return m, pollPoolsAfterDelay()
		}
		// Settled: refresh the selected pool's nodes so the nodes pane
		// reflects the new size.
		if len(msg.nodePools) > 0 {
			m.k8sNodesLoading = true
			return m, m.fetchNodes(msg.cluster, msg.nodePools[m.k8sBrowserPoolCursor].id)
		}
		return m, nil

	case k8sPoolUpdatedMsg:
		m.loading = true
		m, clear := m.flashNote(msg.note, kubeConfigNoteDuration)
		return m, tea.Batch(clear, m.spin.Tick, m.fetchNodePools(m.k8sBrowserCluster))

	case k8sPoolPollTickMsg:
		// Only poll while the K8s browser is on screen.
		if m.state == stateK8sBrowser {
			return m, m.fetchNodePools(m.k8sBrowserCluster)
		}
		return m, nil

	case k8sNodesMsg:
		// Drop responses for a pool the cursor has already moved away from;
		// fetches race when scrolling quickly through pools.
		if m.k8sBrowserPoolCursor < len(m.k8sBrowserNodePools) &&
			msg.nodePoolID != m.k8sBrowserNodePools[m.k8sBrowserPoolCursor].id {
			return m, nil
		}
		m.loading = false // set by F5 refresh
		m.k8sNodesLoading = false
		m.k8sBrowserNodes = msg.nodes
		m.k8sBrowserNodeCursor = 0
		m.k8sBrowserNodeScrollY = 0
		// Keep polling while any node is still rebooting.
		if m.state == stateK8sBrowser && hasTransientNode(msg.nodes) {
			return m, pollNodesAfterDelay()
		}
		return m, nil

	case k8sNodePollTickMsg:
		// Only poll if still in the K8s browser and the pool is available.
		if m.state == stateK8sBrowser && len(m.k8sBrowserNodePools) > 0 && m.k8sBrowserPoolCursor < len(m.k8sBrowserNodePools) {
			poolID := m.k8sBrowserNodePools[m.k8sBrowserPoolCursor].id
			return m, m.fetchNodes(m.k8sBrowserCluster, poolID)
		}
		return m, nil

	case k8sNodeRebootedMsg:
		m.loading = false
		// Refresh nodes for the selected pool.
		if len(m.k8sBrowserNodePools) > 0 && m.k8sBrowserPoolCursor < len(m.k8sBrowserNodePools) {
			poolID := m.k8sBrowserNodePools[m.k8sBrowserPoolCursor].id
			m.k8sNodesLoading = true
			return m, m.fetchNodes(m.k8sBrowserCluster, poolID)
		}
		return m, nil

	case k8sNodeReplacedMsg:
		m.loading = false
		// Refresh nodes — the replaced node will transition through deleting → new node appears.
		if len(m.k8sBrowserNodePools) > 0 && m.k8sBrowserPoolCursor < len(m.k8sBrowserNodePools) {
			poolID := m.k8sBrowserNodePools[m.k8sBrowserPoolCursor].id
			m.k8sNodesLoading = true
			return m, m.fetchNodes(m.k8sBrowserCluster, poolID)
		}
		return m, nil

	case kubeConfigMsg:
		m.loading = false
		// Saved to disk rather than copied via OSC 52: a whole kubeconfig is
		// far larger than most terminals accept in a clipboard sequence, so
		// the copy was silently dropped. Flash the path in the top bar.
		return m.flashNote("Saved → "+tildePath(msg.path), kubeConfigNoteDuration)

	case serversMsg:
		// On success the fresh list (possibly empty) replaces the old one; on
		// failure the last known good servers stay on screen and the error
		// rides in the pane note — a transient poll failure must not wipe the
		// list or raise the dashboard error pane.
		if msg.err == nil {
			m.servers = msg.servers
			m.serverFetchErr = nil
		} else {
			m.serverFetchErr = msg.err
		}
		m.loading = false
		if m.state == stateDashboard && m.activeService == serviceInstance {
			// Keep polling while any server is transitioning (starting/stopping).
			if hasTransientServer(m.servers) {
				return m, pollServersAfterDelay()
			}
			// Resolve the selected server's private IP (routed-IP servers).
			return m, m.selectedServerPrivateIPCmd()
		}
		return m, nil

	case serverPollTickMsg:
		// Only poll while the Instances list is on screen.
		if m.state == stateDashboard && m.activeService == serviceInstance {
			return m, m.fetchServers()
		}
		return m, nil

	case serverActionDoneMsg:
		m.loading = true
		return m, tea.Batch(m.spin.Tick, m.fetchServers())

	case serverPrivateIPMsg:
		m.privateIPLoadingID = ""
		if msg.ip != "" {
			if m.privateIPs == nil {
				m.privateIPs = make(map[string]string)
			}
			m.privateIPs[msg.serverID] = msg.ip
		}
		return m, nil

	case volumesMsg:
		// A non-nil list is authoritative data (possibly empty); a nil list
		// means that half could not be fetched (total failure), in which case
		// the last known good data stays on screen next to the error note.
		if msg.volumes != nil {
			m.volumes = msg.volumes
		}
		if msg.snapshots != nil {
			m.snapshots = msg.snapshots
		}
		m.volFetchErr = msg.err
		m.loading = false
		// Keep polling while a snapshot is being taken or a volume is
		// transitioning (creating/attaching/...), like the server list.
		if m.state == stateDashboard && m.activeService == serviceVolumes &&
			hasTransientVolume(m.volumes, m.snapshots) {
			return m, pollVolumesAfterDelay()
		}
		return m, nil

	case volumePollTickMsg:
		// Only poll while the Volumes & Snapshots list is on screen.
		if m.state == stateDashboard && m.activeService == serviceVolumes {
			return m, m.fetchVolumes()
		}
		return m, nil

	case snapshotDeletedMsg, volumeDeletedMsg, volumeAttachedMsg, volumeDetachedMsg:
		m.loading = true
		return m, tea.Batch(m.spin.Tick, m.fetchVolumes())

	case loadFIPsMsg:
		// A non-nil list is authoritative data (possibly empty); a nil list
		// means the fetch failed, so the last known good data stays on screen
		// next to the error note.
		if msg.fips != nil {
			m.fips = msg.fips
		}
		m.fipFetchErr = msg.err
		if msg.err == nil {
			m.fipsLoaded = true
		}
		return m, m.finishDashboardLoad()

	case fipsMsg:
		if msg.fips != nil {
			m.fips = msg.fips
		}
		m.fipFetchErr = msg.err
		m.loading = false
		// Keep polling while an IP is transitioning (pending), like the
		// server and volume lists.
		if m.state == stateDashboard && m.activeService == serviceFIPs &&
			hasTransientFIP(m.fips) {
			return m, pollFIPsAfterDelay()
		}
		return m, nil

	case fipPollTickMsg:
		// Only poll while the IPs & FIPs list is on screen.
		if m.state == stateDashboard && m.activeService == serviceFIPs {
			return m, m.fetchFIPs()
		}
		return m, nil

	case fipCreatedMsg, fipDeletedMsg, fipAttachDoneMsg:
		m.loading = true
		return m, tea.Batch(m.spin.Tick, m.fetchFIPs())

	case secretVersionsMsg:
		m.loading = false
		m.secBrowserSecret = msg.secret
		m.secBrowserVersions = msg.versions
		m.secBrowserCursor = 0
		m.secBrowserScrollY = 0
		m.secBrowserFilter = ""
		m.secBrowserFiltering = false
		m.secShowContent = false
		m.secContent = ""
		m.state = stateSecretsBrowser
		return m, nil

	case secretVersionContentMsg:
		m.loading = false
		m.secContent = msg.content
		m.secContentRevision = msg.revision
		m.secShowContent = true
		return m, nil

	case secretVersionCreatedMsg:
		m.loading = true
		return m, tea.Batch(m.spin.Tick, m.fetchSecretVersions(m.secBrowserSecret))

	case secretVersionUpdatedMsg:
		m.loading = true
		return m, tea.Batch(m.spin.Tick, m.fetchSecretVersions(m.secBrowserSecret))

	case secretCreatedMsg:
		m.loading = true
		return m, tea.Batch(m.spin.Tick, m.fetchData())

	case secretDeletedMsg:
		m.loading = true
		return m, tea.Batch(m.spin.Tick, m.fetchData())

	case iamDataMsg:
		m.loading = false
		m.iamUsers = msg.users
		m.iamApplications = msg.applications
		m.iamGroups = msg.groups
		m.iamPolicies = msg.policies
		m.iamAPIKeys = msg.apiKeys
		m.iamLogs = msg.logs
		m.iamLoaded = true
		m.iamCursor = 0
		m.iamScrollY = 0
		// Build an ID→name map so principals/bearers/actors show human names.
		m.iamNames = make(map[string]string, len(msg.users)+len(msg.applications)+len(msg.groups))
		for _, u := range msg.users {
			m.iamNames[u.id] = u.email
		}
		for _, a := range msg.applications {
			m.iamNames[a.id] = a.name
		}
		for _, g := range msg.groups {
			m.iamNames[g.id] = g.name
		}
		m.state = stateIAMBrowser
		return m, nil

	case bucketContentsMsg:
		m.loading = false
		m.browserBucket = msg.bucket
		m.browserPrefix = msg.prefix
		m.browserEntries = msg.entries
		m.browserCursor = 0
		m.browserScrollY = 0
		m.browserScrollX = 0
		m.browserSelected = make(map[string]bool)
		m.downloadMsg = "" // a new directory listing supersedes any export notice
		m.state = stateObjectBrowser
		return m, nil

	// ── Per-service dashboard load messages ──
	// Each assigns its slice and resets its own list cursor, then hands off to
	// finishDashboardLoad, which decrements pendingLoads and — once the last
	// service has landed — runs the shared "load finished" coordination.
	// (serversMsg/volumesMsg are handled further down: they double as the
	// polling/refetch path and deliberately do not touch pendingLoads.)

	case projectsMsg:
		m.projects = msg.projects
		return m, m.finishDashboardLoad()

	case clustersMsg:
		// On success the fresh list (possibly empty) replaces the old one and
		// the cursor resets; on failure the last known good clusters stay put
		// and the error rides in the pane note instead. The Home card flips to
		// real numbers only on success (see the *Loaded flags on rootModel).
		if msg.err == nil {
			m.clusters = msg.clusters
			m.clusterFetchErr = nil
			m.clustersLoaded = true
			m.clusterCursor = 0
		} else {
			m.clusterFetchErr = msg.err
		}
		return m, m.finishDashboardLoad()

	case loadServersMsg:
		if msg.err == nil {
			m.servers = msg.servers
			m.serverFetchErr = nil
			m.serversLoaded = true
			m.instCursor = 0
			m.instScrollY = 0
		} else {
			m.serverFetchErr = msg.err
		}
		return m, m.finishDashboardLoad()

	case loadVolumesMsg:
		// A non-nil list is authoritative data (possibly empty); a nil list
		// means that half could not be fetched, so the last known good data
		// stays on screen next to the error note.
		if msg.volumes != nil {
			m.volumes = msg.volumes
		}
		if msg.snapshots != nil {
			m.snapshots = msg.snapshots
		}
		m.volFetchErr = msg.err
		if msg.err == nil {
			m.volumesLoaded = true
		}
		return m, m.finishDashboardLoad()

	case bucketsMsg:
		if msg.err == nil {
			m.buckets = msg.buckets
			m.bucketFetchErr = nil
			m.bucketsLoaded = true
			m.bucketCursor = 0
			m.bucketScrollY = 0
			m.bucketScrollX = 0
			m.prevBucketSel = -1
		} else {
			m.bucketFetchErr = msg.err
		}
		return m, m.finishDashboardLoad()

	case registryMsg:
		// Registry failures are treated as empty (the service may not be
		// enabled), so the card flips to its number unconditionally.
		m.registryNamespaces = msg.namespaces
		m.registryLoaded = true
		m.registryCursor = 0
		m.registryScrollY = 0
		return m, m.finishDashboardLoad()

	case secretsMsg:
		// Secrets failures are treated as empty (the service may not be
		// enabled), so the card flips to its number unconditionally.
		m.secrets = msg.secrets
		m.secretsLoaded = true
		m.secretCursor = 0
		m.secretScrollY = 0
		return m, m.finishDashboardLoad()

	case sizeMsg:
		for i := range m.buckets {
			if m.buckets[i].name == msg.bucketName {
				m.buckets[i].sizeBytes = msg.sizeBytes
				m.buckets[i].objCount = msg.objCount
				m.buckets[i].sizeReady = true
				m.buckets[i].sizeApprox = false
				break
			}
		}
		if m.bucketExactLoading == msg.bucketName {
			m.bucketExactLoading = ""
		}
		return m, nil

	case cockpitSizesMsg:
		return m.applyCockpitSizes(msg)

	case bucketTrendMsg:
		return m.applyBucketTrend(msg)

	case billingOverviewMsg:
		m.loading = false
		m.billingMonths = msg.months
		m.billingDetail = msg.detail
		m.billingPeriod = msg.period
		m.billingCurrentDiscount = msg.detailDiscount
		m.billingCursor = 0
		m.billingScrollY = 0
		return m, nil

	case homeBillingMsg:
		// Home billing card data. Never touches m.loading — the home fetch
		// runs in parallel with fetchData, and a billing failure is carried
		// in the message (ok=false) instead of an errMsg.
		m.homeBillingCurrent = msg.current
		m.homeBillingPrev = msg.prev
		m.homeBillingLoaded = true
		m.homeBillingOK = msg.ok
		return m, nil

	case billingExportDoneMsg:
		m.loading = false
		m.billingExportMsg = "Exported → " + msg.path
		return m, nil

	case tea.PasteMsg:
		if msg.Content == "" {
			return m, nil
		}
		if m.input.active {
			runes := []rune(m.input.value)
			insert := []rune(msg.Content)
			newRunes := make([]rune, 0, len(runes)+len(insert))
			newRunes = append(newRunes, runes[:m.input.cursor]...)
			newRunes = append(newRunes, insert...)
			newRunes = append(newRunes, runes[m.input.cursor:]...)
			m.input.value = string(newRunes)
			m.input.cursor += len(insert)
			m.input.errStr = ""
		} else if m.bucketFiltering {
			m.bucketFilter += msg.Content
			m.bucketCursor = 0
			m.bucketScrollY = 0
		} else if m.registryFiltering {
			m.registryFilter += msg.Content
			m.registryCursor = 0
			m.registryScrollY = 0
		} else if m.regBrowserFiltering {
			m.regBrowserFilter += msg.Content
			m.regBrowserCursor = 0
			m.regBrowserScrollY = 0
		} else if m.regTagFiltering {
			m.regTagFilter += msg.Content
			m.regBrowserTagCursor = 0
			m.regBrowserTagScrollY = 0
		} else if m.secretFiltering {
			m.secretFilter += msg.Content
			m.secretCursor = 0
			m.secretScrollY = 0
		} else if m.secBrowserFiltering {
			m.secBrowserFilter += msg.Content
			m.secBrowserCursor = 0
			m.secBrowserScrollY = 0
		} else if m.iamFiltering {
			m.iamFilter += msg.Content
			m.iamCursor = 0
			m.iamScrollY = 0
		} else if m.instFiltering {
			m.instFilter += msg.Content
			m.instCursor = 0
			m.instScrollY = 0
		} else if m.volFiltering {
			m.volFilter += msg.Content
			m.volCursor = 0
			m.volScrollY = 0
			m.volSnapCursor = 0
			m.volSnapScrollY = 0
		} else if m.fipFiltering {
			m.fipFilter += msg.Content
			m.fipCursor = 0
			m.fipScrollY = 0
		}
		return m, nil

	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}

	return m, nil
}

// ─────────────────────────────────────────────
// View
// ─────────────────────────────────────────────

func (m rootModel) View() tea.View {
	var content string
	switch m.state {
	case stateProfilePicker:
		content = m.drawProfilePicker()
	case stateObjectBrowser:
		content = m.drawObjectBrowser()
	case stateRegistryBrowser:
		content = m.drawRegistryBrowser()
	case stateK8sBrowser:
		content = m.drawK8sBrowser()
	case stateSecretsBrowser:
		content = m.drawSecretsBrowser()
	case stateIAMBrowser:
		content = m.drawIAMBrowser()
	default:
		content = m.drawDashboard()
	}
	if m.helpOverlay {
		content = m.renderHelp()
	}
	return tea.View{
		Content:     content,
		AltScreen:   true,
		WindowTitle: "Scaleway TUI " + version,
	}
}

// ─────────────────────────────────────────────
// main
// ─────────────────────────────────────────────

// parseCLIArgs parses command-line args (the entries after the program name).
// It recognises -version; -h/-help and unknown flags are surfaced through the
// returned error (flag.ErrHelp for help, anything else for a parse failure),
// with the usage/error message written to usageOut. Split out from main so
// tests can drive it without launching the TUI or tripping os.Exit.
func parseCLIArgs(args []string, usageOut io.Writer) (showVersion bool, err error) {
	fs := flag.NewFlagSet("scw-tui", flag.ContinueOnError)
	fs.SetOutput(usageOut)
	fs.BoolVar(&showVersion, "version", false, "print the version and exit")
	fs.Usage = func() { printUsage(fs) }
	if err = fs.Parse(args); err != nil {
		return false, err
	}
	return showVersion, nil
}

// printUsage writes the -help message to the flag set's output.
func printUsage(fs *flag.FlagSet) {
	header := "scw-tui — a keyboard-driven terminal UI for Scaleway\n\n" +
		"Usage: scw-tui [flags]\n\n" +
		"Flags:\n"
	fmt.Fprint(fs.Output(), header) //nolint:errcheck // usage text to a terminal; errors are irrelevant
	fs.PrintDefaults()
}

func main() {
	showVersion, err := parseCLIArgs(os.Args[1:], os.Stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0) // -h/-help: usage already printed
		}
		os.Exit(2) // parse error: message already printed
	}
	if showVersion {
		fmt.Println("scw-tui " + version)
		return
	}

	// Use the SDK's own config loader — reads ~/.config/scw/config.yaml
	// (or $SCW_CONFIG_PATH) and handles all XDG path logic for us.
	scwCfg, err := scw.LoadConfig()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error loading Scaleway config: %v\n", err)
		fmt.Fprintln(os.Stderr, "hint: run `scw init` to create a config file")
		os.Exit(1)
	}

	// Extract profile names from the SDK config.
	// scw.Config exposes Profiles as a map[string]*Profile.
	names := make([]string, 0, len(scwCfg.Profiles))
	for name := range scwCfg.Profiles {
		names = append(names, name)
	}
	if len(names) == 0 {
		fmt.Fprintln(os.Stderr, "error: no profiles found in Scaleway config — run `scw init` first")
		os.Exit(1)
	}

	tuiCfg := loadTUIConfig()

	// Pre-select the last-used profile if it still exists.
	cursor := 0
	for i, n := range names {
		if n == tuiCfg.ActiveProfile {
			cursor = i
			break
		}
	}

	spin := spinner.New(
		spinner.WithSpinner(spinner.Dot),
		spinner.WithStyle(lipgloss.NewStyle().Foreground(colRed)),
	)

	m := rootModel{
		spin:          spin,
		state:         stateProfilePicker,
		project:       "Select Project...",
		scwCfg:        scwCfg,
		profileNames:  names,
		profileCursor: cursor,
		pickerAction:  pickerActionConnect,
		prevBucketSel: -1,
		savedRegion:   tuiCfg.ActiveRegion,
	}

	p := tea.NewProgram(m)
	teaProgram = p
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
