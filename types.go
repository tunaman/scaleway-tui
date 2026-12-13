package main

import (
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/scaleway/scaleway-sdk-go/scw"
)

// ─────────────────────────────────────────────
// Data types
// ─────────────────────────────────────────────

// bucketEntry represents one row in the object browser — either a virtual
// folder (isDir=true, Size=0) or a real object.
type bucketEntry struct {
	name         string // display name (basename only, no prefix)
	fullKey      string // full S3 key / prefix
	isDir        bool
	size         int64
	lastModified time.Time
	storageClass string
}

type bucket struct {
	name      string
	created   string
	sizeBytes int64
	objCount  int
	sizeReady bool
	// sizeApprox is true when sizeBytes/objCount come from Cockpit metrics
	// (refreshed ~hourly) rather than from an exact recursive listing.
	sizeApprox bool
	// growth30d is the Cockpit-reported size change over the last 30 days;
	// hasGrowth is false when unknown (no Cockpit, or bucket < 30 days old).
	growth30d int64
	hasGrowth bool
}

type cluster struct {
	id      string
	name    string
	status  string
	version string
	region  string
}

type nodePool struct {
	id             string
	name           string
	status         string
	nodeType       string
	size           uint32
	minSize        uint32
	maxSize        uint32
	version        string
	autoscaling    bool
	autohealing    bool
	zone           string
	rootVolumeType string
	rootVolumeSize uint64 // bytes
	availability   string // instance stock: "available", "scarce", "shortage"; "" if unknown
}

type k8sNode struct {
	id         string
	name       string
	status     string
	publicIPv4 string
}

// instanceServer is one row in the Instances list (a Scaleway Instance / VM).
type instanceServer struct {
	id             string
	name           string
	status         string // "running", "stopped", "stopped in place", "starting", "stopping", "locked"
	commercialType string // e.g. "GP1-M"
	zone           string // e.g. "fr-par-1"
	publicIP       string
	privateIP      string   // set for pre-routed-IP servers; empty for routed-IP servers
	ipamIPIDs      []string // IPAM IDs of the server's private NIC IPs (routed-IP servers)
	protected      bool
	tags           []string
	created        time.Time
	volumes        []instanceVolume
}

type instanceVolume struct {
	name    string // map key from the API ("0", "1", ...)
	size    uint64 // bytes
	volType string // "l_ssd", "b_ssd", ...
	boot    bool
}

// volumeItem is one row in the Volumes list.
type volumeItem struct {
	id         string
	name       string
	size       uint64 // bytes
	volType    string // "sbs_5k", "l_ssd", "b_ssd", ...
	state      string // "available", "in_use", "snapshotting", "creating", ...
	zone       string
	serverName string // attached server's name ("" when unknown/not attached)
	serverID   string // attached server's ID (set for sbs volumes via reference)
	refState   string // status of the server reference ("attached", "attaching", "detaching"); "" when not attached
	createdAt  time.Time
}

// snapshotItem is one row in the Snapshots list.
type snapshotItem struct {
	id         string
	name       string
	size       uint64 // bytes
	volType    string
	state      string // "available", "snapshotting", "importing", ...
	zone       string
	baseVolume string // name of the volume the snapshot was taken from
	createdAt  time.Time
}

// fipItem is one row in the IPs & FIPs list: a flexible (mobility) IP from
// the Instance API's IP endpoint, attached to a server or reserved detached.
type fipItem struct {
	id         string
	address    string
	isIPv6     bool
	state      string // "attached", "detached", "pending", "error"
	zone       string
	serverName string // attached server's name ("" when detached)
	serverID   string // attached server's ID ("" when detached)
	reverse    string // PTR record ("" when unset)
	ipamID     string // backing IPAM IP's ID
	tags       []string
}

// volConfirmAction is which volume/snapshot action is awaiting confirmation.
const (
	volActionNone = iota
	volActionDeleteVolume
	volActionDeleteSnapshot
	volActionAttach
	volActionDetach
)

// fipConfirmAction is which IP action is awaiting confirmation.
const (
	fipActionNone = iota
	fipActionDelete
	fipActionAttach
	fipActionDetach
)

// instConfirmAction is which server power action is awaiting confirmation.
const (
	instActionNone = iota
	instActionPowerOn
	instActionPowerOff
	instActionReboot
)

type registryNamespace struct {
	id         string
	name       string
	endpoint   string
	imageCount uint32
	sizeBytes  uint64
	status     string
	isPublic   bool
}

type registryTag struct {
	id   string
	name string
}

type registryImage struct {
	id         string
	name       string
	tags       []registryTag
	sizeBytes  uint64
	status     string
	visibility string
	updatedAt  time.Time
}

type projectItem struct {
	name string
	id   string
}

type secretItem struct {
	id           string
	name         string
	status       string
	versionCount uint32
	description  string
	updatedAt    time.Time
	createdAt    time.Time
}

type secretVersion struct {
	revision    uint32
	status      string
	description string
	latest      bool
	createdAt   time.Time
	updatedAt   time.Time
}

// ─────────────────────────────────────────────
// IAM data types (organization-scoped, read-only)
// ─────────────────────────────────────────────

// IAM sub-tabs shown in the browser tab strip.
const (
	iamTabUsers = iota
	iamTabApplications
	iamTabGroups
	iamTabPolicies
	iamTabAPIKeys
	iamTabLogs
	iamTabCount
)

type iamUser struct {
	id          string
	email       string
	userType    string // "owner" / "member"
	status      string // "activated" / "invitation_pending" / ""
	mfa         bool
	lastLoginAt time.Time
	tags        []string
}

type iamApplication struct {
	id          string
	name        string
	description string
	nbAPIKeys   uint32
	tags        []string
}

type iamGroup struct {
	id          string
	name        string
	description string
	nbUsers     int
	nbApps      int
	tags        []string
}

type iamPolicy struct {
	id            string
	name          string
	nbRules       uint32
	principalKind string // "User" / "Group" / "Application" / "—"
	principalID   string // resolved to a name at render time when possible
	tags          []string
}

type iamAPIKey struct {
	accessKey   string
	description string
	bearerKind  string // "User" / "Application"
	bearerID    string // resolved to a name at render time when possible
	createdAt   time.Time
	expiresAt   time.Time // zero = never expires
}

type iamLog struct {
	id           string
	createdAt    time.Time
	action       string // "created" / "updated" / "deleted"
	resourceType string // "user" / "api_key" / ...
	resourceID   string
	bearerID     string // actor, resolved to a name at render time when possible
}

// ─────────────────────────────────────────────
// Tea messages
// ─────────────────────────────────────────────

// The dashboard's initial/refresh load used to arrive as a single dataMsg
// carrying every list. It is now split into one message per service so each
// can be fetched independently and concurrently (fetchData dispatches them
// under tea.Batch and counts them with rootModel.pendingLoads). Each
// per-service handler assigns its slice, flips its Home card's *Loaded flag,
// resets its own list cursor, and decrements pendingLoads; when the last one
// lands, finishDashboardLoad runs the shared coordination that used to hang
// off the single dataMsg: clearing the loading flag, resolving the project
// name, kicking off Cockpit bucket sizes + the selected server's private IP,
// and starting volume polling.
//
// Servers and volumes get dedicated load messages (loadServersMsg /
// loadVolumesMsg) rather than reusing serversMsg / volumesMsg, because those
// also carry the polling/refetch path — sharing them would let a poll tick
// decrement pendingLoads mid-load.

// projectsMsg carries the account's projects (filtered of utility ones).
type projectsMsg struct {
	projects []projectItem
}

// clustersMsg carries the region's K8s clusters. err is non-nil when the
// listing failed; the handler keeps the last known good clusters and the K8s
// pane shows the error instead of claiming the region is empty.
type clustersMsg struct {
	clusters []cluster
	err      error
}

// loadServersMsg carries the server list for a dashboard load cycle. Unlike
// serversMsg (the polling/refetch path) it is only sent by fetchData, so it
// can safely decrement pendingLoads. err rides along when the listing failed
// (the last known good servers stay on screen next to the error note).
type loadServersMsg struct {
	servers []instanceServer
	err     error
}

// loadVolumesMsg carries the volumes + snapshots lists for a dashboard load
// cycle. Unlike volumesMsg (the polling/refetch path) it is only sent by
// fetchData. err rides along when part of the fetch failed (the lists then
// carry whatever succeeded).
type loadVolumesMsg struct {
	volumes   []volumeItem
	snapshots []snapshotItem
	err       error
}

// loadFIPsMsg carries the IPs & FIPs list for a dashboard load cycle. Unlike
// fipsMsg (the polling/refetch path) it is only sent by fetchData. err rides
// along when part of the fetch failed (the list then carries whatever
// succeeded).
type loadFIPsMsg struct {
	fips []fipItem
	err  error
}

// bucketsMsg carries the project's S3 buckets. err is non-nil when the
// listing failed; the handler keeps the last known good buckets and the
// Object Storage pane shows the error instead of claiming the project is
// empty.
type bucketsMsg struct {
	buckets []bucket
	err     error
}

// registryMsg carries the region's registry namespaces (empty when the
// listing failed — registry may not be enabled).
type registryMsg struct {
	namespaces []registryNamespace
}

// secretsMsg carries the region's secrets (empty when the listing failed —
// secrets may not be enabled).
type secretsMsg struct {
	secrets []secretItem
}

// cockpitSizesMsg carries Cockpit-reported usage for every bucket of a
// project + region. err is non-nil when Cockpit couldn't be used (the
// dashboard then falls back to exact sizes). newToken is a freshly created
// query token to persist.
type cockpitSizesMsg struct {
	projectID string
	region    scw.Region
	sizes     map[string]bucketUsage
	newToken  string
	// baseURL + token are set on success so later per-bucket trend queries
	// can reuse them.
	baseURL string
	token   string
	err     error
}

// bucketTrendMsg carries one bucket's 30-day size history from Cockpit.
type bucketTrendMsg struct {
	bucket    string
	projectID string
	region    scw.Region
	points    []trendPoint
	err       error
}

// bucketTrend is a cached bucketTrendMsg result (err set = fetch failed).
type bucketTrend struct {
	points []trendPoint
	err    error
}

type sizeMsg struct {
	bucketName string
	sizeBytes  int64
	objCount   int
}

type bucketContentsMsg struct {
	bucket  string
	prefix  string
	entries []bucketEntry
}

type deleteMsg struct {
	bucket string
	prefix string // prefix to re-fetch after deletion
}

// inputMode describes what the input overlay is creating.
type inputMode int

const (
	inputModeBucket inputMode = iota
	inputModeFolder
	inputModeUpload
	inputModeDownload
	inputModeSecretNewVersion
	inputModeSecretUpdateDesc
	inputModeSecret
	inputModeK8sScale
	inputModeFipZone
)

// createDoneMsg is sent after a successful create/upload operation.
// uploadProgressMsg carries the latest byte count from the upload goroutine.
type uploadProgressMsg struct {
	filename  string
	bytesRead int64
	total     int64
	done      bool
}

// downloadProgressMsg carries byte progress for the current file of a
// (possibly multi-file) download. done=true marks the final file.
type downloadProgressMsg struct {
	filename  string
	bytesRead int64
	total     int64
	fileNum   int
	fileTotal int
	done      bool
	summary   string // final "Downloaded N file(s) → dir" line (only when done)
}

type createDoneMsg struct {
	// For bucket creation we re-fetch the full bucket list.
	// For folder/upload we re-fetch the current browser prefix.
	isBucket bool
	bucket   string
	prefix   string
}

type registryImagesMsg struct {
	namespace registryNamespace
	images    []registryImage
}

type registryImageDeletedMsg struct{}
type registryTagsDeletedMsg struct {
	imageID  string
	tagNames []string
}
type registryTagsMsg struct {
	imageID string
	tags    []registryTag
}

type secretVersionsMsg struct {
	secret   secretItem
	versions []secretVersion
}

type secretVersionContentMsg struct {
	revision uint32
	content  string
}

// iamDataMsg carries all six IAM lists loaded in one shot.
type iamDataMsg struct {
	users        []iamUser
	applications []iamApplication
	groups       []iamGroup
	policies     []iamPolicy
	apiKeys      []iamAPIKey
	logs         []iamLog
}

type secretVersionCreatedMsg struct{}
type secretVersionUpdatedMsg struct{}
type secretCreatedMsg struct{}
type secretDeletedMsg struct{}

type k8sNodePoolsMsg struct {
	cluster   cluster
	nodePools []nodePool
}

type k8sNodesMsg struct {
	nodePoolID string
	nodes      []k8sNode
}

type k8sNodeRebootedMsg struct{}
type k8sNodeReplacedMsg struct{}
type k8sNodePollTickMsg struct{}

// k8sPoolUpdatedMsg is sent after a pool mutation (scale or autohealing
// toggle) succeeds. note flashes in the top bar.
type k8sPoolUpdatedMsg struct{ note string }

// k8sPoolPollTickMsg refreshes the pool list while a pool is transitioning
// (scaling / upgrading / deleting).
type k8sPoolPollTickMsg struct{}

// kubeConfigMsg reports where the cluster kubeconfig was saved.
type kubeConfigMsg struct{ path string }

// serversMsg carries the Instances list (all zones of the active region).
// err is non-nil when the listing failed; the handler keeps the last known
// good servers (so a transient poll failure doesn't wipe the list or raise the
// dashboard error pane) and the Instances pane shows the error note.
type serversMsg struct {
	servers []instanceServer
	err     error
}

// serverActionDoneMsg is sent after a successful power action; triggers a
// refetch so the new state (starting/stopping/...) is shown.
type serverActionDoneMsg struct{}

// serverPollTickMsg fires every few seconds while any server is in a
// transient state, mirroring the K8s node polling.
type serverPollTickMsg struct{}

// serverPrivateIPMsg carries the resolved private IP for one server (looked
// up via IPAM for routed-IP servers). ip is "" when no IPv4 could be found.
type serverPrivateIPMsg struct {
	serverID string
	ip       string
}

// volumesMsg carries the Volumes & Snapshots lists (all zones of the region).
// err is nil when every sub-fetch succeeded; otherwise it describes the
// failures (volumes/snapshots may then be partial, or nil when nothing
// could be fetched at all).
type volumesMsg struct {
	volumes   []volumeItem
	snapshots []snapshotItem
	err       error
}

// volumePollTickMsg fires every few seconds while a volume or snapshot is in
// a transient state, mirroring the server/node polling.
type volumePollTickMsg struct{}

type snapshotDeletedMsg struct{}
type volumeDeletedMsg struct{}
type volumeAttachedMsg struct{}
type volumeDetachedMsg struct{}

// fipsMsg carries the IPs & FIPs list (all zones of the region; the polling/
// refetch path). err is nil when every sub-fetch succeeded; otherwise it
// describes the failures (the list may then be partial, or nil when nothing
// could be fetched at all).
type fipsMsg struct {
	fips []fipItem
	err  error
}

// fipPollTickMsg fires every few seconds while an IP is in a transient state
// (pending), mirroring the server/volume polling.
type fipPollTickMsg struct{}

type fipCreatedMsg struct{}
type fipDeletedMsg struct{}
type fipAttachDoneMsg struct{}

type errMsg struct{ err error }

func (e errMsg) Error() string { return e.err.Error() }

// clipboardNoteClearedMsg clears the "Copied → clipboard" status note in
// the top bar after it has been on screen for a couple of seconds.
type clipboardNoteClearedMsg struct{}

// ─────────────────────────────────────────────
// Billing data types
// ─────────────────────────────────────────────

// billingMonth holds aggregated consumption for a single billing period.
type billingMonth struct {
	period     string             // "YYYY-MM"
	totalExTax float64            // total excl. tax in EUR (pre-discount)
	discount   float64            // discount applied in EUR (0 when project-filtered)
	byCategory map[string]float64 // category → EUR
}

// billingConsumptionRow is one row in the detail table.
type billingConsumptionRow struct {
	category string
	product  string
	valueEUR float64
}

// billingOverviewMsg carries the data for the billing overview screen.
type billingOverviewMsg struct {
	months         []billingMonth          // last N months, chronological
	detail         []billingConsumptionRow // current/selected month detail
	period         string                  // currently displayed period "YYYY-MM"
	detailDiscount float64                 // discount for the detail period (0 when project-filtered)
}

// homeBillingMsg carries the current/previous month consumption totals for
// the Home overview's billing card. Unlike billingOverviewMsg it never
// arrives as an errMsg: a billing failure (restricted permissions, API down)
// is reported in the message via ok=false so the rest of the dashboard keeps
// working.
type homeBillingMsg struct {
	current float64 // this month's total excl. tax (EUR), partial month included
	prev    float64 // last month's total excl. tax (EUR)
	ok      bool    // false when the billing API could not be reached
}

// billingExportDoneMsg is sent when CSV export completes.
type billingExportDoneMsg struct{ path string }

// clientsReadyMsg is sent after a profile is selected and clients are built.
type clientsReadyMsg struct {
	scwClient             *scw.Client
	minioClient           *minio.Client
	profileName           string
	region                string
	defaultProjectID      string // read directly from the profile, no API call needed
	defaultOrganizationID string // read directly from the profile, used for billing API
}
