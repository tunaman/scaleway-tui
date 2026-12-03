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

func (m rootModel) filteredServers() []instanceServer {
	if m.instFilter == "" {
		return m.servers
	}
	needle := strings.ToLower(m.instFilter)
	var out []instanceServer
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
	if m.volFilter == "" {
		return m.volumes
	}
	needle := strings.ToLower(m.volFilter)
	var out []volumeItem
	for _, v := range m.volumes {
		if strings.Contains(strings.ToLower(v.name), needle) ||
			strings.Contains(strings.ToLower(v.volType), needle) ||
			strings.Contains(strings.ToLower(v.state), needle) ||
			strings.Contains(strings.ToLower(v.zone), needle) ||
			strings.Contains(strings.ToLower(v.serverName), needle) {
			out = append(out, v)
		}
	}
	return out
}

func (m rootModel) filteredSnapshots() []snapshotItem {
	if m.volFilter == "" {
		return m.snapshots
	}
	needle := strings.ToLower(m.volFilter)
	var out []snapshotItem
	for _, s := range m.snapshots {
		if strings.Contains(strings.ToLower(s.name), needle) ||
			strings.Contains(strings.ToLower(s.volType), needle) ||
			strings.Contains(strings.ToLower(s.state), needle) ||
			strings.Contains(strings.ToLower(s.zone), needle) ||
			strings.Contains(strings.ToLower(s.baseVolume), needle) {
			out = append(out, s)
		}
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
