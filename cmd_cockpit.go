package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	cockpit "github.com/scaleway/scaleway-sdk-go/api/cockpit/v1"
	"github.com/scaleway/scaleway-sdk-go/scw"
)

// ─────────────────────────────────────────────
// Cockpit — approximate bucket sizes
//
// Scaleway publishes per-bucket Object Storage metrics to the project's
// built-in ("scaleway" origin) Cockpit metrics data source, refreshed about
// once an hour. One PromQL query returns the size (or object count) of every
// bucket at once, which is far cheaper than listing every object.
//
// Querying needs a Cockpit token (the API key can't query). scw-tui creates a
// read_only_metrics token named cockpitTokenName on first use and stores its
// secret in ~/.config/scw-tui/config.json, keyed per project + region.
// Any failure here is non-fatal: the dashboard falls back to the exact
// (recursive listing) size calculation.
// ─────────────────────────────────────────────

const (
	cockpitTokenName     = "scw-tui"
	cockpitMetricBytes   = "object_storage_bucket_usage_bytes_total"
	cockpitMetricObjects = "object_storage_bucket_objects_total"
)

// cockpitGrowthQuery is each bucket's total size change (all storage
// classes) over the last 30 days. Buckets younger than that have no sample
// 30 days back and drop out of the result. Cockpit's default (free) metrics
// retention is 31 days, so 30 days is the longest window that always works.
var cockpitGrowthQuery = fmt.Sprintf(
	"sum by (resource_id) (%[1]s) - sum by (resource_id) (%[1]s offset 30d)", cockpitMetricBytes)

// cockpitState values (rootModel.cockpitState).
const (
	cockpitIdle = iota
	cockpitPending
	cockpitDone
)

// cockpitBucketLabels are the labels that may carry the bucket name, in order
// of preference. Scaleway's docs name the bucket label "resource_id"; the
// others are accepted in case the metric uses them instead.
var cockpitBucketLabels = []string{"resource_name", "resource_id", "bucket", "bucket_name"}

// errCockpitUnauthorized marks a rejected token (deleted or expired), so the
// caller can create a fresh one and retry once.
var errCockpitUnauthorized = errors.New("cockpit token rejected")

// bucketUsage is one bucket's Cockpit-reported usage.
type bucketUsage struct {
	sizeBytes int64
	objCount  int
	growth30d int64 // size change over the last 30 days
	hasGrowth bool  // false when the bucket has no sample 30 days back
}

func cockpitTokenKey(projectID string, region scw.Region) string {
	return projectID + "/" + string(region)
}

// persistCockpitToken stores a freshly created Cockpit token secret under its
// project/region key. The API returns the secret only once, so it is saved as
// soon as it exists — no later, or the token is orphaned and unusable.
func persistCockpitToken(projectID string, region scw.Region, token string) {
	if token == "" {
		return
	}
	key := cockpitTokenKey(projectID, region)
	updateTUIConfig(func(c *tuiConfig) {
		if c.CockpitTokens == nil {
			c.CockpitTokens = map[string]string{}
		}
		c.CockpitTokens[key] = token
	})
}

// applyCockpitSizes handles cockpitSizesMsg: it persists a new token, fills
// in approximate sizes (never overwriting an exact count) and then lets
// maybeCalculateSize fall back to an exact count for the selected bucket
// when Cockpit had nothing for it.
func (m rootModel) applyCockpitSizes(msg cockpitSizesMsg) (rootModel, tea.Cmd) {
	// The token secret is returned by the API only once: persist it even when
	// the rest of the result is stale, or the token is orphaned server-side.
	persistCockpitToken(msg.projectID, msg.region, msg.newToken)
	if msg.projectID != m.projectID || msg.region != m.region() {
		return m, nil // stale: the region or profile changed meanwhile
	}
	m.cockpitState = cockpitDone
	m.cockpitErr = msg.err
	m.cockpitURL, m.cockpitToken = msg.baseURL, msg.token
	for i := range m.buckets {
		b := &m.buckets[i]
		u, ok := msg.sizes[b.name]
		if !ok {
			continue
		}
		b.growth30d, b.hasGrowth = u.growth30d, u.hasGrowth
		if b.sizeReady && !b.sizeApprox {
			continue // keep the exact count; growth still applies
		}
		b.sizeBytes, b.objCount = u.sizeBytes, u.objCount
		b.sizeReady, b.sizeApprox = true, true
	}
	m.prevBucketSel = -1
	return m, m.maybeCalculateSize()
}

// fetchCockpitBucketSizes looks up the project's Scaleway metrics data source,
// ensures a query token exists and fetches size + object count for every
// bucket in one go.
func (m rootModel) fetchCockpitBucketSizes() tea.Cmd {
	client := m.scwClient
	projectID := m.projectID
	region := m.region()
	return func() tea.Msg {
		msg := cockpitSizesMsg{projectID: projectID, region: region}
		if client == nil || projectID == "" {
			msg.err = errors.New("no project ID in the active profile")
			return msg
		}
		api := cockpit.NewRegionalAPI(client)

		baseURL, err := cockpitMetricsURL(api, projectID, region)
		if err != nil {
			msg.err = err
			return msg
		}

		token := loadTUIConfig().CockpitTokens[cockpitTokenKey(projectID, region)]
		if token == "" {
			if token, err = createCockpitToken(api, projectID, region); err != nil {
				msg.err = err
				return msg
			}
			msg.newToken = token
		}

		sizes, err := queryBucketUsage(baseURL, token, string(region))
		if errors.Is(err, errCockpitUnauthorized) && msg.newToken == "" {
			// The stored token was deleted or revoked: replace it once.
			if token, err = createCockpitToken(api, projectID, region); err != nil {
				msg.err = err
				return msg
			}
			msg.newToken = token
			sizes, err = queryBucketUsage(baseURL, token, string(region))
		}
		msg.sizes, msg.err = sizes, err
		if err == nil {
			msg.baseURL, msg.token = baseURL, token
		}
		return msg
	}
}

// cockpitMetricsURL returns the URL of the project's Scaleway-managed metrics
// data source in the region.
func cockpitMetricsURL(api *cockpit.RegionalAPI, projectID string, region scw.Region) (string, error) {
	resp, err := api.ListDataSources(&cockpit.RegionalAPIListDataSourcesRequest{
		Region:    region,
		ProjectID: projectID,
		Origin:    cockpit.DataSourceOriginScaleway,
		Types:     []cockpit.DataSourceType{cockpit.DataSourceTypeMetrics},
	})
	if err != nil {
		return "", fmt.Errorf("list cockpit data sources: %w", err)
	}
	for _, ds := range resp.DataSources {
		if ds.URL != "" {
			return ds.URL, nil
		}
	}
	return "", errors.New("no Scaleway metrics data source in Cockpit")
}

// createCockpitToken creates a read-only metrics token and returns its secret.
// The secret is returned only once, so a token whose secret was lost (an
// earlier run created one but never stored it — quit or region switch while
// the fetch was in flight) can never be reused: creation then fails with 409
// because the name is taken. Recover by deleting the stale token(s) and
// retrying once, so the flow self-heals instead of failing forever.
func createCockpitToken(api *cockpit.RegionalAPI, projectID string, region scw.Region) (string, error) {
	secret, err := createCockpitTokenOnce(api, projectID, region)
	if err == nil {
		return secret, nil
	}
	var respErr *scw.ResponseError
	if !errors.As(err, &respErr) || respErr.StatusCode != http.StatusConflict {
		return "", err
	}
	if derr := deleteCockpitTokens(api, projectID, region); derr != nil {
		return "", err // cleanup failed; keep the original (more specific) error
	}
	return createCockpitTokenOnce(api, projectID, region)
}

// createCockpitTokenOnce performs a single CreateToken call.
func createCockpitTokenOnce(api *cockpit.RegionalAPI, projectID string, region scw.Region) (string, error) {
	tok, err := api.CreateToken(&cockpit.RegionalAPICreateTokenRequest{
		Region:      region,
		ProjectID:   projectID,
		Name:        cockpitTokenName,
		TokenScopes: []cockpit.TokenScope{cockpit.TokenScopeReadOnlyMetrics},
	})
	if err != nil {
		return "", fmt.Errorf("create cockpit token: %w", err)
	}
	if tok.SecretKey == nil || *tok.SecretKey == "" {
		return "", errors.New("create cockpit token: no secret key returned")
	}
	return *tok.SecretKey, nil
}

// deleteCockpitTokens deletes every token named cockpitTokenName from the
// project: tokens whose secret was never stored and are therefore unusable.
func deleteCockpitTokens(api *cockpit.RegionalAPI, projectID string, region scw.Region) error {
	resp, err := api.ListTokens(&cockpit.RegionalAPIListTokensRequest{
		Region:    region,
		ProjectID: projectID,
	})
	if err != nil {
		return fmt.Errorf("list cockpit tokens: %w", err)
	}
	for _, tok := range resp.Tokens {
		if tok.Name != cockpitTokenName {
			continue
		}
		if err := api.DeleteToken(&cockpit.RegionalAPIDeleteTokenRequest{
			Region:  region,
			TokenID: tok.ID,
		}); err != nil {
			return fmt.Errorf("delete cockpit token %s: %w", tok.ID, err)
		}
	}
	return nil
}

// queryBucketUsage runs the size and object-count queries and merges them per
// bucket. A bucket that only reports one of the two still gets an entry.
func queryBucketUsage(baseURL, token, region string) (map[string]bucketUsage, error) {
	bytesBy, err := queryCockpitVector(baseURL, token, cockpitMetricBytes, region)
	if err != nil {
		return nil, err
	}
	objsBy, err := queryCockpitVector(baseURL, token, cockpitMetricObjects, region)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bucketUsage, len(bytesBy))
	for name, v := range bytesBy {
		u := out[name]
		u.sizeBytes = int64(v)
		out[name] = u
	}
	for name, v := range objsBy {
		u := out[name]
		u.objCount = int(v)
		out[name] = u
	}
	// Growth is a nice-to-have: a failed query leaves the column empty
	// rather than failing the sizes.
	if growthBy, err := queryCockpitVector(baseURL, token, cockpitGrowthQuery, region); err == nil {
		for name, v := range growthBy {
			if u, ok := out[name]; ok {
				u.growth30d, u.hasGrowth = int64(v), true
				out[name] = u
			}
		}
	}
	return out, nil
}

// promResponse is the subset of the Prometheus query API response we use.
// Instant queries fill Value, range queries fill Values.
type promResponse struct {
	Status string `json:"status"`
	Error  string `json:"error"`
	Data   struct {
		Result []struct {
			Metric map[string]string `json:"metric"`
			Value  [2]any            `json:"value"`  // [unix ts, "value"]
			Values [][2]any          `json:"values"` // range: [[unix ts, "value"], ...]
		} `json:"result"`
	} `json:"data"`
}

// promSample parses one [unix ts, "value"] pair.
func promSample(p [2]any) (ts float64, v float64, ok bool) {
	ts, ok = p[0].(float64)
	if !ok {
		return 0, 0, false
	}
	s, ok := p[1].(string)
	if !ok {
		return 0, 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, 0, false
	}
	return ts, v, true
}

// cockpitPromQuery calls a Prometheus API endpoint ("query" or
// "query_range") on the Cockpit data source.
func cockpitPromQuery(baseURL, token, endpoint string, params url.Values) (*promResponse, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	u := strings.TrimRight(baseURL, "/") + "/prometheus/api/v1/" + endpoint + "?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, fmt.Errorf("cockpit query: %w", err)
	}
	req.Header.Set("X-Token", token)

	resp, err := http.DefaultClient.Do(req) // #nosec G704 -- URL comes from the Cockpit API's data source list
	if err != nil {
		return nil, fmt.Errorf("cockpit query: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, errCockpitUnauthorized
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, fmt.Errorf("cockpit query: %w", err)
	}
	var pr promResponse
	if err := json.Unmarshal(body, &pr); err != nil {
		return nil, fmt.Errorf("cockpit query: HTTP %d: %w", resp.StatusCode, err)
	}
	if resp.StatusCode != http.StatusOK || pr.Status != "success" {
		return nil, fmt.Errorf("cockpit query: HTTP %d: %s", resp.StatusCode, pr.Error)
	}
	return &pr, nil
}

// queryCockpitVector runs an instant PromQL query (a metric name or an
// expression) and returns its latest value per bucket name. Series labelled with another region are skipped.
func queryCockpitVector(baseURL, token, metric, region string) (map[string]float64, error) {
	pr, err := cockpitPromQuery(baseURL, token, "query", url.Values{"query": {metric}})
	if err != nil {
		return nil, err
	}

	out := make(map[string]float64, len(pr.Data.Result))
	for _, r := range pr.Data.Result {
		if rg := r.Metric["region"]; rg != "" && region != "" && rg != region {
			continue
		}
		name := ""
		for _, l := range cockpitBucketLabels {
			if v := r.Metric[l]; v != "" {
				name = v
				break
			}
		}
		if name == "" {
			continue
		}
		_, v, ok := promSample(r.Value)
		if !ok {
			continue
		}
		// Several series for one bucket (e.g. per storage class) add up.
		out[name] += v
	}
	return out, nil
}

// ─────────────────────────────────────────────
// Cockpit — 30-day size trend for one bucket
// ─────────────────────────────────────────────

const (
	trendDays   = 30
	trendPoints = 30 // one sparkline cell per point; fits the bucket info pane
)

// trendPoint is one sample of a bucket's total size.
type trendPoint struct {
	ts    int64 // unix seconds
	bytes int64
}

// fetchBucketTrend fetches the bucket's total size (all storage classes)
// over the last trendDays, sampled at trendPoints evenly spaced points.
func (m rootModel) fetchBucketTrend(bucketName string) tea.Cmd {
	baseURL, token := m.cockpitURL, m.cockpitToken
	projectID, region := m.projectID, m.region()
	return func() tea.Msg {
		msg := bucketTrendMsg{bucket: bucketName, projectID: projectID, region: region}
		end := time.Now().Unix()
		span := int64(trendDays * 24 * 3600)
		step := span / (trendPoints - 1)
		query := fmt.Sprintf("sum(%s{resource_id=%s})", cockpitMetricBytes, strconv.Quote(bucketName))
		pr, err := cockpitPromQuery(baseURL, token, "query_range", url.Values{
			"query": {query},
			"start": {strconv.FormatInt(end-span, 10)},
			"end":   {strconv.FormatInt(end, 10)},
			"step":  {strconv.FormatInt(step, 10)},
		})
		if err != nil {
			msg.err = err
			return msg
		}
		for _, r := range pr.Data.Result {
			for _, p := range r.Values {
				if ts, v, ok := promSample(p); ok {
					msg.points = append(msg.points, trendPoint{ts: int64(ts), bytes: int64(v)})
				}
			}
		}
		return msg
	}
}

// maybeFetchTrend returns a trend fetch for the bucket unless it is cached,
// already loading, or Cockpit isn't usable.
func (m *rootModel) maybeFetchTrend(bucketName string) tea.Cmd {
	if m.cockpitURL == "" || m.cockpitToken == "" || m.bucketTrendLoading == bucketName {
		return nil
	}
	if _, ok := m.bucketTrends[bucketName]; ok {
		return nil
	}
	m.bucketTrendLoading = bucketName
	return m.fetchBucketTrend(bucketName)
}

// applyBucketTrend handles bucketTrendMsg. A failed fetch is cached too (as
// an entry with err set) so moving the cursor doesn't retry it in a loop; F5
// clears the cache.
func (m rootModel) applyBucketTrend(msg bucketTrendMsg) (rootModel, tea.Cmd) {
	if msg.projectID != m.projectID || msg.region != m.region() {
		return m, nil
	}
	if m.bucketTrendLoading == msg.bucket {
		m.bucketTrendLoading = ""
	}
	if m.bucketTrends == nil {
		m.bucketTrends = map[string]bucketTrend{}
	}
	m.bucketTrends[msg.bucket] = bucketTrend{points: msg.points, err: msg.err}
	// The cursor may have moved on while this was loading.
	return m, m.maybeCalculateSize()
}

// trendDelta returns the size change over the last `days` days of the
// trend and the number of days actually covered (less than `days` for a
// bucket younger than that). ok is false with fewer than two points.
func trendDelta(points []trendPoint, days int) (delta int64, coveredDays int, ok bool) {
	if len(points) < 2 {
		return 0, 0, false
	}
	last := points[len(points)-1]
	from := last.ts - int64(days)*24*3600
	for _, p := range points {
		if p.ts >= from {
			if p.ts == last.ts {
				return 0, 0, false
			}
			covered := int((last.ts - p.ts + 12*3600) / (24 * 3600)) // round to whole days
			return last.bytes - p.bytes, covered, true
		}
	}
	return 0, 0, false
}

// sparkline renders values as block characters scaled between their min and
// max. A flat series renders as a row of the lowest block.
func sparkline(points []trendPoint) string {
	const blocks = "▁▂▃▄▅▆▇█"
	runes := []rune(blocks)
	if len(points) == 0 {
		return ""
	}
	lo, hi := points[0].bytes, points[0].bytes
	for _, p := range points {
		// util.go's min/max are int-only and shadow the builtins.
		if p.bytes < lo {
			lo = p.bytes
		}
		if p.bytes > hi {
			hi = p.bytes
		}
	}
	var b strings.Builder
	for _, p := range points {
		idx := 0
		if hi > lo {
			idx = int(float64(p.bytes-lo) / float64(hi-lo) * float64(len(runes)-1))
		}
		b.WriteRune(runes[idx])
	}
	return b.String()
}

// formatBytesDelta formats a signed size change, e.g. "+1.20 GB", "−3 B".
func formatBytesDelta(d int64) string {
	switch {
	case d > 0:
		return "+" + formatBytes(d)
	case d < 0:
		return "−" + formatBytes(-d)
	}
	return "±0 B"
}

// formatBytesShort formats a size with one decimal and up to TB, keeping the
// bucket list columns narrow: "1.2 TB", "340.0 MB", "12 B".
func formatBytesShort(d int64) string {
	switch {
	case d >= 1<<40:
		return fmt.Sprintf("%.1f TB", float64(d)/(1<<40))
	case d >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(d)/(1<<30))
	case d >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(d)/(1<<20))
	case d >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(d)/(1<<10))
	}
	return fmt.Sprintf("%d B", d)
}

// formatSize formats a bucket's size for the list's SIZE column, or "—"
// while unknown.
func formatSize(b bucket) string {
	if !b.sizeReady {
		return "—"
	}
	return formatBytesShort(b.sizeBytes)
}

// formatGrowth formats a 30-day size change for the bucket list's growth
// column: "+1.2 GB", "−340.0 MB", "0 B", or "—" when unknown.
func formatGrowth(b bucket) string {
	switch {
	case !b.hasGrowth:
		return "—"
	case b.growth30d > 0:
		return "+" + formatBytesShort(b.growth30d)
	case b.growth30d < 0:
		return "−" + formatBytesShort(-b.growth30d)
	}
	return "0 B"
}
