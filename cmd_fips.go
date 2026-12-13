package main

import (
	"errors"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/scaleway/scaleway-sdk-go/api/instance/v1"
	"github.com/scaleway/scaleway-sdk-go/scw"
)

// ─────────────────────────────────────────────
// IPs & FIPs — fetch + attach/detach/delete/reserve
// ─────────────────────────────────────────────

// fipFromSDK converts an Instance-API IP into the TUI row type. The attached
// server rides along as a ServerSummary (ID + name), so no lazy name
// resolution is needed like for block volumes.
func fipFromSDK(ip *instance.IP) fipItem {
	it := fipItem{
		id:      ip.ID,
		address: ip.Address.String(),
		isIPv6:  ip.Type == instance.IPTypeRoutedIPv6,
		state:   string(ip.State),
		zone:    string(ip.Zone),
		ipamID:  ip.IpamID,
		tags:    ip.Tags,
	}
	if ip.Server != nil {
		it.serverID = ip.Server.ID
		it.serverName = ip.Server.Name
	}
	if ip.Reverse != nil {
		it.reverse = *ip.Reverse
	}
	return it
}

// listZoneFIPs fetches one zone's flexible IPs (project-filtered, paginated).
// The ListIPs API requires exactly one of the Server/Detached filters, so
// "all IPs of this zone" is the union of the two listings (Detached=false and
// Detached=true) — a detached IP can answer both calls, hence the dedupe by
// ID.
func (m rootModel) listZoneFIPs(api *instance.API, zone string) ([]fipItem, error) {
	var fips []fipItem
	seen := make(map[string]bool)
	for _, detached := range []bool{false, true} {
		count := uint64(0)
		page := int32(1)
		for {
			req := &instance.ListIPsRequest{
				Zone:     scw.Zone(zone),
				Detached: &detached,
				PerPage:  scw.Uint32Ptr(100),
				Page:     scw.Int32Ptr(page),
			}
			if m.projectID != "" {
				req.Project = &m.projectID
			}
			resp, err := api.ListIPs(req)
			if err != nil {
				return nil, err
			}
			count += uint64(len(resp.IPs))
			for _, ip := range resp.IPs {
				if ip == nil || seen[ip.ID] {
					continue
				}
				seen[ip.ID] = true
				fips = append(fips, fipFromSDK(ip))
			}
			if len(resp.IPs) == 0 || count >= uint64(resp.TotalCount) {
				break
			}
			page++
		}
	}
	return fips, nil
}

// listFIPsAllZones fetches every flexible IP in the active region (all zones).
// Successful zone fetches are always kept; the returned error (nil when
// everything succeeded) carries the failures of the zones that didn't, so a
// dead zone or a missing permission never silently hides the rest. On total
// failure it returns (nil, err); a non-nil list is always authoritative data
// (possibly empty).
func (m rootModel) listFIPsAllZones() ([]fipItem, error) {
	fips := make([]fipItem, 0, 16)
	var errs []error
	api := instance.NewAPI(m.scwClient)
	for _, zone := range regionZones(string(m.region())) {
		z, err := m.listZoneFIPs(api, zone)
		if err != nil {
			errs = append(errs, fmt.Errorf("list IPs %s: %w", zone, err))
			continue
		}
		fips = append(fips, z...)
	}
	if len(errs) == 0 {
		return fips, nil
	}
	if len(fips) == 0 {
		return nil, errors.Join(errs...)
	}
	return fips, errors.Join(errs...)
}

// hasTransientFIP reports whether any IP is in a state that resolves itself
// (pending). The list polls every few seconds while this is true.
func hasTransientFIP(fips []fipItem) bool {
	for _, f := range fips {
		if f.state == "pending" {
			return true
		}
	}
	return false
}

// fetchFIPs lists all flexible IPs in the active region. Failures (even
// partial ones) ride along in fipsMsg so the pane can show a note instead of
// pretending the project has no IPs.
func (m rootModel) fetchFIPs() tea.Cmd {
	return func() tea.Msg {
		fips, err := m.listFIPsAllZones()
		return fipsMsg{fips: fips, err: err}
	}
}

// pollFIPsAfterDelay waits 3 seconds then fires a fipPollTickMsg, used to
// refresh while an IP is transitioning.
func pollFIPsAfterDelay() tea.Cmd {
	return func() tea.Msg {
		time.Sleep(3 * time.Second)
		return fipPollTickMsg{}
	}
}

// attachFIP attaches (or moves) an IP to a server in the same zone by setting
// its server reference (UpdateIP.Server takes the target server's ID).
func (m rootModel) attachFIP(fip fipItem, serverID string) tea.Cmd {
	return func() tea.Msg {
		api := instance.NewAPI(m.scwClient)
		if _, err := api.UpdateIP(&instance.UpdateIPRequest{
			Zone:   scw.Zone(fip.zone),
			IP:     fip.id,
			Server: &instance.NullableStringValue{Value: serverID},
		}); err != nil {
			return errMsg{fmt.Errorf("attach IP: %w", err)}
		}
		return fipAttachDoneMsg{}
	}
}

// detachFIP detaches an IP from its server (UpdateIP.Server set to null).
func (m rootModel) detachFIP(fip fipItem) tea.Cmd {
	return func() tea.Msg {
		api := instance.NewAPI(m.scwClient)
		if _, err := api.UpdateIP(&instance.UpdateIPRequest{
			Zone:   scw.Zone(fip.zone),
			IP:     fip.id,
			Server: &instance.NullableStringValue{Null: true},
		}); err != nil {
			return errMsg{fmt.Errorf("detach IP: %w", err)}
		}
		return fipAttachDoneMsg{}
	}
}

// deleteFIP deletes a flexible IP reservation.
func (m rootModel) deleteFIP(fip fipItem) tea.Cmd {
	return func() tea.Msg {
		api := instance.NewAPI(m.scwClient)
		if err := api.DeleteIP(&instance.DeleteIPRequest{
			Zone: scw.Zone(fip.zone),
			IP:   fip.id,
		}); err != nil {
			return errMsg{fmt.Errorf("delete IP: %w", err)}
		}
		return fipDeletedMsg{}
	}
}

// createFIP reserves a new routed-IPv4 flexible IP in zone, detached — attach
// it to a server with A afterwards.
func (m rootModel) createFIP(zone string) tea.Cmd {
	return func() tea.Msg {
		api := instance.NewAPI(m.scwClient)
		req := &instance.CreateIPRequest{
			Zone: scw.Zone(zone),
			Type: instance.IPTypeRoutedIPv4,
		}
		if m.projectID != "" {
			req.Project = &m.projectID
		}
		if _, err := api.CreateIP(req); err != nil {
			return errMsg{fmt.Errorf("reserve IP: %w", err)}
		}
		return fipCreatedMsg{}
	}
}
