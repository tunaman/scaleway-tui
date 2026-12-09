package main

import (
	"time"

	tea "charm.land/bubbletea/v2"
	billing "github.com/scaleway/scaleway-sdk-go/api/billing/v2beta1"
	"github.com/scaleway/scaleway-sdk-go/scw"
)

// ─────────────────────────────────────────────
// Home overview — data fetching
// ─────────────────────────────────────────────

// fetchHomeBilling fetches the current and previous month's consumption
// totals for the Home overview's billing card. It runs in parallel with
// fetchData on startup and never returns errMsg: a billing failure (restricted
// permissions, API down) is reported in the homeBillingMsg via ok=false, so a
// billing problem can never replace the dashboard with an error pane.
//
// Org-scoped when an organization ID is known, otherwise the default project.
func (m rootModel) fetchHomeBilling() tea.Cmd {
	orgID := m.organizationID
	defaultProjectID := m.projectID
	return func() tea.Msg {
		api := billing.NewAPI(m.scwClient)
		now := time.Now()

		current, err := monthTotal(api, now.Format("2006-01"), orgID, defaultProjectID)
		if err != nil {
			return homeBillingMsg{ok: false}
		}
		prev, perr := monthTotal(api, now.AddDate(0, -1, 0).Format("2006-01"), orgID, defaultProjectID)
		if perr != nil {
			// Keep the current total; the delta just stays unknown.
			return homeBillingMsg{current: current, ok: true}
		}
		return homeBillingMsg{current: current, prev: prev, ok: true}
	}
}

// monthTotal sums one billing period's consumption, excluding tax. A failure
// on the first page is an error; later pages are best-effort (matching
// fetchBillingOverview's tolerance for restricted listings).
func monthTotal(api *billing.API, period, orgID, defaultProjectID string) (float64, error) {
	var total float64
	var page int32 = 1
	for {
		req := &billing.ListConsumptionsRequest{
			BillingPeriod: &period,
			Page:          scw.Int32Ptr(page),
		}
		if orgID != "" {
			req.OrganizationID = &orgID
		} else if defaultProjectID != "" {
			req.ProjectID = &defaultProjectID
		}
		resp, err := api.ListConsumptions(req)
		if err != nil {
			if page == 1 {
				return 0, err
			}
			break
		}
		for _, c := range resp.Consumptions {
			total += moneyToFloat(c.Value)
		}
		if uint64(len(resp.Consumptions)) >= uint64(resp.TotalCount) {
			break
		}
		page++
	}
	return total, nil
}
