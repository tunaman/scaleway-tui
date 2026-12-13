package main

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// ─────────────────────────────────────────────
// Filter helpers + maybeCalculateSize
// ─────────────────────────────────────────────

func (m rootModel) filteredRegistryNamespaces() []registryNamespace {
	if m.registryFilter == "" {
		return m.registryNamespaces
	}
	needle := strings.ToLower(m.registryFilter)
	var out []registryNamespace
	for _, ns := range m.registryNamespaces {
		if strings.Contains(strings.ToLower(ns.name), needle) {
			out = append(out, ns)
		}
	}
	return out
}

func (m rootModel) filteredRegistryImages() []registryImage {
	if m.regBrowserFilter == "" {
		return m.regBrowserImages
	}
	needle := strings.ToLower(m.regBrowserFilter)
	var out []registryImage
	for _, img := range m.regBrowserImages {
		if strings.Contains(strings.ToLower(img.name), needle) {
			out = append(out, img)
		}
	}
	return out
}

// filteredRegistryTags returns the tags of img filtered by the current regTagFilter.
func (m rootModel) filteredRegistryTags(img registryImage) []registryTag {
	if m.regTagFilter == "" {
		return img.tags
	}
	needle := strings.ToLower(m.regTagFilter)
	var out []registryTag
	for _, t := range img.tags {
		if strings.Contains(strings.ToLower(t.name), needle) {
			out = append(out, t)
		}
	}
	return out
}

// filteredBuckets returns the buckets whose names contain the filter string
// (case-insensitive), ordered per m.bucketSort: by size or by 30-day growth,
// largest first and unknown last. Unsorted and unfiltered, m.buckets itself
// is returned without allocating; a sorted result is always a copy.
func (m rootModel) filteredBuckets() []bucket {
	out := m.buckets
	if m.bucketFilter != "" {
		needle := strings.ToLower(m.bucketFilter)
		out = nil
		for _, b := range m.buckets {
			if strings.Contains(strings.ToLower(b.name), needle) {
				out = append(out, b)
			}
		}
	}
	var key func(bucket) (int64, bool)
	switch m.bucketSort {
	case bucketSortSize:
		key = func(b bucket) (int64, bool) { return b.sizeBytes, b.sizeReady }
	case bucketSortGrowth:
		key = func(b bucket) (int64, bool) { return b.growth30d, b.hasGrowth }
	default:
		return out
	}
	out = slices.Clone(out) // never reorder m.buckets itself
	slices.SortStableFunc(out, func(a, b bucket) int {
		av, aok := key(a)
		bv, bok := key(b)
		switch {
		case aok != bok:
			if aok {
				return -1
			}
			return 1
		case av > bv:
			return -1
		case av < bv:
			return 1
		}
		return 0
	})
	return out
}

// sortCopy returns rows sorted by cmp; the input slice is never reordered
// (a copy is always allocated), mirroring filteredBuckets' sorted path.
func sortCopy[T any](rows []T, cmp func(a, b T) int) []T {
	out := slices.Clone(rows)
	slices.SortStableFunc(out, cmp)
	return out
}

// cmpStr compares two strings case-insensitively; the empty string sorts
// last (unattached volumes, unresolved servers, …).
func cmpStr(a, b string) int {
	if a == "" {
		if b == "" {
			return 0
		}
		return 1
	}
	if b == "" {
		return -1
	}
	return strings.Compare(strings.ToLower(a), strings.ToLower(b))
}

// cmpUintDesc orders unsigned values largest first (the bucket-sort
// convention for size columns).
func cmpUintDesc(a, b uint64) int {
	switch {
	case a > b:
		return -1
	case a < b:
		return 1
	}
	return 0
}

func (m rootModel) filteredServers() []instanceServer {
	out := m.servers
	if m.instFilter != "" {
		needle := strings.ToLower(m.instFilter)
		out = nil
		for _, s := range m.servers {
			if strings.Contains(strings.ToLower(s.name), needle) ||
				strings.Contains(strings.ToLower(s.publicIP), needle) ||
				strings.Contains(strings.ToLower(s.privateIP), needle) ||
				strings.Contains(strings.ToLower(s.zone), needle) ||
				strings.Contains(strings.ToLower(s.commercialType), needle) ||
				strings.Contains(strings.ToLower(s.status), needle) {
				out = append(out, s)
			}
		}
	}
	switch m.instSort {
	case instSortName:
		return sortCopy(out, func(a, b instanceServer) int { return cmpStr(a.name, b.name) })
	case instSortType:
		return sortCopy(out, func(a, b instanceServer) int { return cmpStr(a.commercialType, b.commercialType) })
	case instSortState:
		return sortCopy(out, func(a, b instanceServer) int { return cmpStr(a.status, b.status) })
	case instSortAZ:
		return sortCopy(out, func(a, b instanceServer) int { return cmpStr(a.zone, b.zone) })
	}
	return out
}

// selectedServer returns the server under the cursor, or nil when the list is
// empty or the cursor is out of range.
func (m rootModel) selectedServer() *instanceServer {
	visible := m.filteredServers()
	if len(visible) == 0 || m.instCursor >= len(visible) {
		return nil
	}
	return &visible[m.instCursor]
}

func (m rootModel) filteredVolumes() []volumeItem {
	out := m.volumes
	if m.volFilter != "" {
		needle := strings.ToLower(m.volFilter)
		out = nil
		for _, v := range m.volumes {
			if strings.Contains(strings.ToLower(v.name), needle) ||
				strings.Contains(strings.ToLower(v.volType), needle) ||
				strings.Contains(strings.ToLower(v.state), needle) ||
				strings.Contains(strings.ToLower(v.zone), needle) ||
				strings.Contains(strings.ToLower(v.serverName), needle) {
				out = append(out, v)
			}
		}
	}
	switch m.volSort {
	case volSortName:
		// Sort by the displayed (CSI-prefix-stripped) name, as rendered.
		return sortCopy(out, func(a, b volumeItem) int {
			return cmpStr(volumeDisplayName(a.name), volumeDisplayName(b.name))
		})
	case volSortSize:
		return sortCopy(out, func(a, b volumeItem) int { return cmpUintDesc(a.size, b.size) })
	case volSortType:
		return sortCopy(out, func(a, b volumeItem) int { return cmpStr(a.volType, b.volType) })
	case volSortState:
		return sortCopy(out, func(a, b volumeItem) int { return cmpStr(a.state, b.state) })
	case volSortServer:
		// Resolve through volumeServerName so block volumes (server name
		// only known via References) sort like the SERVER column shows.
		return sortCopy(out, func(a, b volumeItem) int {
			return cmpStr(m.volumeServerName(a), m.volumeServerName(b))
		})
	}
	return out
}

func (m rootModel) filteredSnapshots() []snapshotItem {
	out := m.snapshots
	if m.volFilter != "" {
		needle := strings.ToLower(m.volFilter)
		out = nil
		for _, s := range m.snapshots {
			if strings.Contains(strings.ToLower(s.name), needle) ||
				strings.Contains(strings.ToLower(s.volType), needle) ||
				strings.Contains(strings.ToLower(s.state), needle) ||
				strings.Contains(strings.ToLower(s.zone), needle) ||
				strings.Contains(strings.ToLower(s.baseVolume), needle) {
				out = append(out, s)
			}
		}
	}
	switch m.volSnapSort {
	case volSnapSortName:
		return sortCopy(out, func(a, b snapshotItem) int {
			return cmpStr(volumeDisplayName(a.name), volumeDisplayName(b.name))
		})
	case volSnapSortSize:
		return sortCopy(out, func(a, b snapshotItem) int { return cmpUintDesc(a.size, b.size) })
	case volSnapSortType:
		return sortCopy(out, func(a, b snapshotItem) int { return cmpStr(a.volType, b.volType) })
	case volSnapSortState:
		return sortCopy(out, func(a, b snapshotItem) int { return cmpStr(a.state, b.state) })
	case volSnapSortBase:
		return sortCopy(out, func(a, b snapshotItem) int {
			return cmpStr(volumeDisplayName(a.baseVolume), volumeDisplayName(b.baseVolume))
		})
	}
	return out
}

// selectedVolume returns the volume under the cursor (volumes pane), or nil.
func (m rootModel) selectedVolume() *volumeItem {
	visible := m.filteredVolumes()
	if len(visible) == 0 || m.volCursor >= len(visible) {
		return nil
	}
	return &visible[m.volCursor]
}

// selectedSnapshot returns the snapshot under the cursor (snapshots pane).
func (m rootModel) selectedSnapshot() *snapshotItem {
	visible := m.filteredSnapshots()
	if len(visible) == 0 || m.volSnapCursor >= len(visible) {
		return nil
	}
	return &visible[m.volSnapCursor]
}

func (m rootModel) filteredFIPs() []fipItem {
	out := m.fips
	if m.fipFilter != "" {
		needle := strings.ToLower(m.fipFilter)
		out = nil
		for _, f := range m.fips {
			if strings.Contains(strings.ToLower(f.address), needle) ||
				strings.Contains(strings.ToLower(f.state), needle) ||
				strings.Contains(strings.ToLower(f.zone), needle) ||
				strings.Contains(strings.ToLower(f.serverName), needle) {
				out = append(out, f)
			}
		}
	}
	switch m.fipSort {
	case fipSortAddress:
		return sortCopy(out, func(a, b fipItem) int { return cmpStr(a.address, b.address) })
	case fipSortState:
		return sortCopy(out, func(a, b fipItem) int { return cmpStr(a.state, b.state) })
	case fipSortServer:
		return sortCopy(out, func(a, b fipItem) int { return cmpStr(a.serverName, b.serverName) })
	case fipSortZone:
		return sortCopy(out, func(a, b fipItem) int { return cmpStr(a.zone, b.zone) })
	}
	return out
}

// selectedFIP returns the IP under the cursor, or nil.
func (m rootModel) selectedFIP() *fipItem {
	visible := m.filteredFIPs()
	if len(visible) == 0 || m.fipCursor >= len(visible) {
		return nil
	}
	return &visible[m.fipCursor]
}

func (m rootModel) filteredSecrets() []secretItem {
	if m.secretFilter == "" {
		return m.secrets
	}
	needle := strings.ToLower(m.secretFilter)
	var out []secretItem
	for _, s := range m.secrets {
		if strings.Contains(strings.ToLower(s.name), needle) {
			out = append(out, s)
		}
	}
	return out
}

func (m rootModel) filteredSecretVersions() []secretVersion {
	if m.secBrowserFilter == "" {
		return m.secBrowserVersions
	}
	needle := strings.ToLower(m.secBrowserFilter)
	var out []secretVersion
	for _, v := range m.secBrowserVersions {
		revStr := fmt.Sprintf("%d", v.revision)
		if strings.Contains(revStr, needle) ||
			strings.Contains(strings.ToLower(v.description), needle) ||
			strings.Contains(strings.ToLower(v.status), needle) {
			out = append(out, v)
		}
	}
	return out
}

// ─────────────────────────────────────────────
// IAM filter helpers (multi-field, read m.iamFilter)
// ─────────────────────────────────────────────

func (m rootModel) filteredIAMUsers() []iamUser {
	if m.iamFilter == "" {
		return m.iamUsers
	}
	needle := strings.ToLower(m.iamFilter)
	var out []iamUser
	for _, u := range m.iamUsers {
		if strings.Contains(strings.ToLower(u.email), needle) ||
			strings.Contains(strings.ToLower(u.userType), needle) ||
			strings.Contains(strings.ToLower(u.status), needle) {
			out = append(out, u)
		}
	}
	return out
}

func (m rootModel) filteredIAMApplications() []iamApplication {
	if m.iamFilter == "" {
		return m.iamApplications
	}
	needle := strings.ToLower(m.iamFilter)
	var out []iamApplication
	for _, a := range m.iamApplications {
		if strings.Contains(strings.ToLower(a.name), needle) ||
			strings.Contains(strings.ToLower(a.description), needle) {
			out = append(out, a)
		}
	}
	return out
}

func (m rootModel) filteredIAMGroups() []iamGroup {
	if m.iamFilter == "" {
		return m.iamGroups
	}
	needle := strings.ToLower(m.iamFilter)
	var out []iamGroup
	for _, g := range m.iamGroups {
		if strings.Contains(strings.ToLower(g.name), needle) ||
			strings.Contains(strings.ToLower(g.description), needle) {
			out = append(out, g)
		}
	}
	return out
}

func (m rootModel) filteredIAMPolicies() []iamPolicy {
	if m.iamFilter == "" {
		return m.iamPolicies
	}
	needle := strings.ToLower(m.iamFilter)
	var out []iamPolicy
	for _, p := range m.iamPolicies {
		if strings.Contains(strings.ToLower(p.name), needle) ||
			strings.Contains(strings.ToLower(p.principalKind), needle) ||
			strings.Contains(strings.ToLower(m.iamResolveName(p.principalID)), needle) {
			out = append(out, p)
		}
	}
	return out
}

func (m rootModel) filteredIAMAPIKeys() []iamAPIKey {
	if m.iamFilter == "" {
		return m.iamAPIKeys
	}
	needle := strings.ToLower(m.iamFilter)
	var out []iamAPIKey
	for _, k := range m.iamAPIKeys {
		if strings.Contains(strings.ToLower(k.accessKey), needle) ||
			strings.Contains(strings.ToLower(k.description), needle) ||
			strings.Contains(strings.ToLower(k.bearerKind), needle) ||
			strings.Contains(strings.ToLower(m.iamResolveName(k.bearerID)), needle) {
			out = append(out, k)
		}
	}
	return out
}

func (m rootModel) filteredIAMLogs() []iamLog {
	if m.iamFilter == "" {
		return m.iamLogs
	}
	needle := strings.ToLower(m.iamFilter)
	var out []iamLog
	for _, l := range m.iamLogs {
		if strings.Contains(strings.ToLower(l.action), needle) ||
			strings.Contains(strings.ToLower(l.resourceType), needle) ||
			strings.Contains(strings.ToLower(l.resourceID), needle) ||
			strings.Contains(strings.ToLower(m.iamResolveName(l.bearerID)), needle) {
			out = append(out, l)
		}
	}
	return out
}

// ─────────────────────────────────────────────
// Billing filter helpers
// ─────────────────────────────────────────────

// filteredBillingDetail returns the current period's detail rows, narrowed to
// m.billingCategoryFilter when one is set. Unfiltered it returns m.billingDetail
// without allocating; a category filter always copies.
func (m rootModel) filteredBillingDetail() []billingConsumptionRow {
	if m.billingCategoryFilter == "" {
		return m.billingDetail
	}
	var out []billingConsumptionRow
	for _, r := range m.billingDetail {
		if r.category == m.billingCategoryFilter {
			out = append(out, r)
		}
	}
	return out
}

// billingCategories returns the distinct categories present in the current
// detail list, sorted alphabetically — the category picker's entries.
func (m rootModel) billingCategories() []string {
	seen := make(map[string]bool, len(m.billingDetail))
	cats := make([]string, 0, len(m.billingDetail))
	for _, r := range m.billingDetail {
		if !seen[r.category] {
			seen[r.category] = true
			cats = append(cats, r.category)
		}
	}
	slices.Sort(cats)
	return cats
}

// maybeCalculateSize runs the selection side effects for the highlighted
// bucket: its 30-day Cockpit trend (when not cached) and, when no size is
// known yet, the exact recursive size count.
func (m *rootModel) maybeCalculateSize() tea.Cmd {
	if m.activeService != serviceObjectStorage {
		return nil
	}
	fb := m.filteredBuckets()
	if len(fb) == 0 || m.bucketCursor >= len(fb) {
		return nil
	}
	if m.cockpitState == cockpitPending {
		// Wait for the Cockpit answer; applyCockpitSizes re-runs this.
		return nil
	}
	b := fb[m.bucketCursor]
	trendCmd := m.maybeFetchTrend(b.name)
	if m.bucketCursor == m.prevBucketSel {
		return trendCmd
	}
	m.prevBucketSel = m.bucketCursor
	if b.sizeReady {
		// Already known (Cockpit estimate or an earlier exact count).
		return trendCmd
	}
	return tea.Batch(trendCmd, m.calculateSize())
}
