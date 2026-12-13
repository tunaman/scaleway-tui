package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/minio/minio-go/v7"
	"github.com/scaleway/scaleway-sdk-go/api/account/v3"
	"github.com/scaleway/scaleway-sdk-go/api/k8s/v1"
	"github.com/scaleway/scaleway-sdk-go/api/registry/v1"
	"github.com/scaleway/scaleway-sdk-go/api/secret/v1beta1"
	"github.com/scaleway/scaleway-sdk-go/scw"
)

// ─────────────────────────────────────────────
// Data fetching
// ─────────────────────────────────────────────

// loadServiceCount is how many per-service fetches one dashboard load cycle
// dispatches (and therefore how many times pendingLoads is decremented before
// finishDashboardLoad runs the shared coordination).
const loadServiceCount = 8

// fetchData starts one dashboard load cycle. It batches the independent
// per-service fetch commands (each returning its own message); tea.Batch runs
// them concurrently, so the lists land as soon as their API answers instead of
// serially behind one dataMsg. pendingLoads is armed here (pointer receiver,
// so the mutation survives the tea.Batch argument evaluation at every call
// site) and each per-service handler decrements it; the last one triggers the
// shared "load finished" coordination.
func (m *rootModel) fetchData() tea.Cmd {
	m.pendingLoads = loadServiceCount
	return tea.Batch(
		m.fetchProjects(),
		m.fetchClusters(),
		m.fetchServersForLoad(),
		m.fetchVolumesForLoad(),
		m.fetchFIPsForLoad(),
		m.fetchBuckets(),
		m.fetchRegistryNamespaces(),
		m.fetchSecrets(),
	)
}

// fetchServersForLoad lists servers for a dashboard load cycle. A failure
// rides along in the message (loadServersMsg.err) so the Instances pane can
// show a note; the rest of the dashboard still loads. The polling / refetch
// path uses fetchServers instead.
func (m rootModel) fetchServersForLoad() tea.Cmd {
	return func() tea.Msg {
		servers, err := m.listServersAllZones()
		return loadServersMsg{servers: servers, err: err}
	}
}

// fetchVolumesForLoad lists volumes + snapshots for a dashboard load cycle.
// Failures ride along in the message (the lists carry whatever succeeded),
// matching the old dataMsg. The polling / refetch path uses fetchVolumes.
func (m rootModel) fetchVolumesForLoad() tea.Cmd {
	return func() tea.Msg {
		volumes, snapshots, err := m.listVolumesAllZones()
		return loadVolumesMsg{volumes: volumes, snapshots: snapshots, err: err}
	}
}

// fetchFIPsForLoad lists flexible IPs for a dashboard load cycle. Failures
// ride along in the message (the list carries whatever succeeded). The
// polling / refetch path uses fetchFIPs.
func (m rootModel) fetchFIPsForLoad() tea.Cmd {
	return func() tea.Msg {
		fips, err := m.listFIPsAllZones()
		return loadFIPsMsg{fips: fips, err: err}
	}
}

// finishDashboardLoad is called by every per-service load handler. It
// decrements pendingLoads for the message that just landed; when the last
// service has arrived (pendingLoads == 0) it runs the shared "load finished"
// coordination that used to hang off the single monolithic dataMsg: clearing
// the loading flag, resolving the active project's display name, kicking off
// Cockpit bucket sizes + the selected server's private IP, and starting volume
// / IP polling when something is transient. (The Home cards no longer wait on
// this — each flips from its own per-service *Loaded flag as its fetch lands.)
//
// Pointer receiver: it mutates the model and the handlers return it alongside
// the model (the `return m, m.finishDashboardLoad()` shape), so the mutations
// — and the returned tea.Cmd — survive.
func (m *rootModel) finishDashboardLoad() tea.Cmd {
	m.pendingLoads--
	if m.pendingLoads > 0 {
		return nil // more services still in flight
	}
	m.loading = false
	// Update the display name now that the projects list has resolved.
	for _, p := range m.projects {
		if p.id == m.projectID {
			m.project = p.name
			break
		}
	}
	if m.project == m.projectID && len(m.projects) > 0 {
		// projectID not found in list — fall back to first project name.
		m.project = m.projects[0].name
	}
	// Bucket sizes come from Cockpit first; the exact recursive count only runs
	// (via maybeCalculateSize) once that answer is in.
	m.cockpitState = cockpitPending
	m.cockpitErr = nil
	m.bucketExactLoading = ""
	m.bucketTrends = nil
	m.bucketTrendLoading = ""
	cmds := []tea.Cmd{m.fetchCockpitBucketSizes(), m.selectedServerPrivateIPCmd()}
	if hasTransientVolume(m.volumes, m.snapshots) {
		cmds = append(cmds, pollVolumesAfterDelay())
	}
	if hasTransientFIP(m.fips) {
		cmds = append(cmds, pollFIPsAfterDelay())
	}
	return tea.Batch(cmds...)
}

// fetchProjects lists the account's projects (filtered of utility ones),
// falling back to the default project. The display-name resolution happens in
// finishDashboardLoad once the whole load cycle has landed.
func (m rootModel) fetchProjects() tea.Cmd {
	projectID := m.projectID
	orgID := m.organizationID
	return func() tea.Msg {
		var projects []projectItem
		// Try ListProjects first (requires org ID + permissions). Falls back to
		// GetProject for just the default project, and finally to the raw ID.
		pAPI := account.NewProjectAPI(m.scwClient)
		if orgID != "" {
			var page int32 = 1
			for {
				resp, err := pAPI.ListProjects(&account.ProjectAPIListProjectsRequest{
					OrganizationID: orgID,
					OrderBy:        account.ListProjectsRequestOrderByNameAsc,
					Page:           scw.Int32Ptr(page),
				})
				if err != nil {
					break
				}
				for _, p := range resp.Projects {
					projects = append(projects, projectItem{name: p.Name, id: p.ID})
				}
				if uint64(len(projects)) >= resp.TotalCount {
					break
				}
				page++
			}
		}
		// Filter out utility/infrastructure projects.
		filtered := projects[:0]
		for _, p := range projects {
			lower := strings.ToLower(p.name)
			if strings.Contains(lower, "terraform") || lower == "default" {
				continue
			}
			filtered = append(filtered, p)
		}
		projects = filtered

		// Fall back to default project if ListProjects failed or returned nothing.
		if len(projects) == 0 && projectID != "" {
			if resp, err := pAPI.GetProject(&account.ProjectAPIGetProjectRequest{
				ProjectID: projectID,
			}); err == nil {
				projects = []projectItem{{name: resp.Name, id: resp.ID}}
			} else {
				projects = []projectItem{{name: projectID, id: projectID}}
			}
		}
		return projectsMsg{projects: projects}
	}
}

// fetchClusters lists the region's K8s clusters. A failure rides along in the
// message (clustersMsg.err) so the K8s pane can show a note instead of the
// whole dashboard dying.
func (m rootModel) fetchClusters() tea.Cmd {
	region := m.region()
	projectID := m.projectID
	return func() tea.Msg {
		k8sAPI := k8s.NewAPI(m.scwClient)
		kReq := &k8s.ListClustersRequest{Region: region}
		if projectID != "" {
			kReq.ProjectID = &projectID
		}
		var clusters []cluster
		var page int32 = 1
		for {
			resp, err := k8sAPI.ListClusters(kReq)
			if err != nil {
				return clustersMsg{err: fmt.Errorf("list clusters: %w", err)}
			}
			for _, cl := range resp.Clusters {
				clusters = append(clusters, cluster{
					id:      cl.ID,
					name:    cl.Name,
					status:  string(cl.Status),
					version: cl.Version,
					region:  string(cl.Region),
				})
			}
			if uint64(len(clusters)) >= uint64(resp.TotalCount) {
				break
			}
			page++
			kReq.Page = scw.Int32Ptr(page)
		}
		return clustersMsg{clusters: clusters}
	}
}

// fetchBuckets lists the project's S3 buckets. A failure rides along in the
// message (bucketsMsg.err) so the Object Storage pane can show a note instead
// of the whole dashboard dying.
func (m rootModel) fetchBuckets() tea.Cmd {
	return func() tea.Msg {
		bkts, err := m.minioClient.ListBuckets(context.Background())
		if err != nil {
			return bucketsMsg{err: fmt.Errorf("list buckets: %w", err)}
		}
		var buckets []bucket
		for _, b := range bkts {
			buckets = append(buckets, bucket{
				name:    b.Name,
				created: b.CreationDate.Format("2006-01-02"),
			})
		}
		return bucketsMsg{buckets: buckets}
	}
}

// fetchRegistryNamespaces lists the region's registry namespaces. A failure
// is treated as empty (registry may not be enabled).
func (m rootModel) fetchRegistryNamespaces() tea.Cmd {
	region := m.region()
	projectID := m.projectID
	return func() tea.Msg {
		regAPI := registry.NewAPI(m.scwClient)
		rReq := &registry.ListNamespacesRequest{Region: region}
		if projectID != "" {
			rReq.ProjectID = &projectID
		}
		var namespaces []registryNamespace
		var page int32 = 1
		for {
			resp, err := regAPI.ListNamespaces(rReq)
			if err != nil {
				break // non-fatal: registry may not be enabled
			}
			for _, ns := range resp.Namespaces {
				namespaces = append(namespaces, registryNamespace{
					id:         ns.ID,
					name:       ns.Name,
					endpoint:   ns.Endpoint,
					imageCount: ns.ImageCount,
					sizeBytes:  uint64(ns.Size),
					status:     string(ns.Status),
					isPublic:   ns.IsPublic,
				})
			}
			if uint64(len(namespaces)) >= uint64(resp.TotalCount) {
				break
			}
			page++
			rReq.Page = scw.Int32Ptr(page)
		}
		return registryMsg{namespaces: namespaces}
	}
}

// fetchSecrets lists the region's secrets. A failure is treated as empty
// (secrets may not be enabled).
func (m rootModel) fetchSecrets() tea.Cmd {
	region := m.region()
	projectID := m.projectID
	return func() tea.Msg {
		var secrets []secretItem
		secAPI := secret.NewAPI(m.scwClient)
		sReq := &secret.ListSecretsRequest{Region: region}
		if projectID != "" {
			sReq.ProjectID = &projectID
		}
		var page int32 = 1
		for {
			resp, err := secAPI.ListSecrets(sReq)
			if err != nil {
				break // non-fatal: secrets may not be enabled
			}
			for _, s := range resp.Secrets {
				si := secretItem{
					id:           s.ID,
					name:         s.Name,
					status:       string(s.Status),
					versionCount: s.VersionCount,
				}
				if s.Description != nil {
					si.description = *s.Description
				}
				if s.CreatedAt != nil {
					si.createdAt = *s.CreatedAt
				}
				if s.UpdatedAt != nil {
					si.updatedAt = *s.UpdatedAt
				}
				secrets = append(secrets, si)
			}
			if uint64(len(secrets)) >= resp.TotalCount {
				break
			}
			page++
			sReq.Page = scw.Int32Ptr(page)
		}
		return secretsMsg{secrets: secrets}
	}
}

func (m rootModel) calculateSize() tea.Cmd {
	fb := m.filteredBuckets()
	if len(fb) == 0 || m.bucketCursor >= len(fb) {
		return nil
	}
	targetBucket := fb[m.bucketCursor].name
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var totalSize int64
		var count int
		for obj := range m.minioClient.ListObjects(ctx, targetBucket, minio.ListObjectsOptions{Recursive: true}) {
			if obj.Err != nil {
				continue
			}
			count++
			totalSize += obj.Size
		}
		return sizeMsg{bucketName: targetBucket, sizeBytes: totalSize, objCount: count}
	}
}

// ─────────────────────────────────────────────
// Object browser — fetch
// ─────────────────────────────────────────────

// fetchBucketContents lists one "directory level" of a bucket using a `/`
// delimiter so virtual folders appear as their own entries.
func (m rootModel) fetchBucketContents(bucketName, prefix string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		var entries []bucketEntry

		for obj := range m.minioClient.ListObjects(ctx, bucketName, minio.ListObjectsOptions{
			Prefix:    prefix,
			Recursive: false,
		}) {
			if obj.Err != nil {
				return errMsg{fmt.Errorf("listing %s/%s: %w", bucketName, prefix, obj.Err)}
			}
			// Virtual folder — Key ends with "/"
			if strings.HasSuffix(obj.Key, "/") {
				name := strings.TrimPrefix(obj.Key, prefix)
				name = strings.TrimSuffix(name, "/")
				entries = append(entries, bucketEntry{
					name:    name,
					fullKey: obj.Key,
					isDir:   true,
				})
			} else {
				name := strings.TrimPrefix(obj.Key, prefix)
				sc := obj.StorageClass
				if sc == "" {
					sc = "STANDARD"
				}
				entries = append(entries, bucketEntry{
					name:         name,
					fullKey:      obj.Key,
					isDir:        false,
					size:         obj.Size,
					lastModified: obj.LastModified,
					storageClass: sc,
				})
			}
		}

		return bucketContentsMsg{bucket: bucketName, prefix: prefix, entries: entries}
	}
}

// ─────────────────────────────────────────────
// Create / Upload / Delete cmds
// ─────────────────────────────────────────────

func (m rootModel) createBucket(name string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := m.minioClient.MakeBucket(ctx, name, minio.MakeBucketOptions{
			Region: string(m.region()),
		}); err != nil {
			return errMsg{fmt.Errorf("create bucket: %w", err)}
		}
		return createDoneMsg{isBucket: true}
	}
}

func (m rootModel) createFolder(bucket, prefix, name string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		// S3 folders are zero-byte objects whose key ends with "/".
		key := prefix + strings.TrimSuffix(name, "/") + "/"
		_, err := m.minioClient.PutObject(ctx, bucket, key,
			strings.NewReader(""), 0,
			minio.PutObjectOptions{ContentType: "application/x-directory"},
		)
		if err != nil {
			return errMsg{fmt.Errorf("create folder: %w", err)}
		}
		return createDoneMsg{bucket: bucket, prefix: prefix}
	}
}

func (m rootModel) uploadFile(bucket, prefix, localPath string) tea.Cmd {
	// The cmd fires a goroutine and returns nil immediately.
	// All progress and completion signals arrive via teaProgram.Send().
	return func() tea.Msg {
		f, err := os.Open(localPath) // #nosec G304 -- the user picks the file to upload
		if err != nil {
			return errMsg{fmt.Errorf("open file: %w", err)}
		}

		info, err := f.Stat()
		if err != nil {
			_ = f.Close()
			return errMsg{fmt.Errorf("stat file: %w", err)}
		}
		totalBytes := info.Size()

		base := localPath
		if idx := strings.LastIndexAny(localPath, "/\\"); idx >= 0 {
			base = localPath[idx+1:]
		}
		key := prefix + base
		mc := m.minioClient

		// Notify immediately so the overlay shows total size before reads begin.
		teaProgram.Send(uploadProgressMsg{filename: base, bytesRead: 0, total: totalBytes})

		go func() {
			defer func() { _ = f.Close() }()

			pr := &progressReader{
				r:     f,
				total: totalBytes,
				report: func(read, total int64) {
					teaProgram.Send(uploadProgressMsg{filename: base, bytesRead: read, total: total})
				},
			}

			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()

			_, uploadErr := mc.PutObject(ctx, bucket, key, pr, totalBytes,
				minio.PutObjectOptions{},
			)
			if uploadErr != nil {
				teaProgram.Send(errMsg{fmt.Errorf("upload %s: %w", localPath, uploadErr)})
				return
			}
			teaProgram.Send(uploadProgressMsg{
				filename:  base,
				bytesRead: totalBytes,
				total:     totalBytes,
				done:      true,
			})
		}()

		return nil
	}
}

// progressReader wraps a reader and reports byte counts as they are read.
// Sends are throttled to 50ms so the render loop has time to paint each frame.
// The report callback decides which message type to send (upload vs download).
type progressReader struct {
	r        io.Reader
	total    int64
	read     int64
	lastSent time.Time
	report   func(read, total int64)
}

func (pr *progressReader) Read(p []byte) (int, error) {
	n, err := pr.r.Read(p)
	if n > 0 {
		pr.read += int64(n)
		now := time.Now()
		if now.Sub(pr.lastSent) >= 50*time.Millisecond || pr.read == pr.total {
			pr.lastSent = now
			pr.report(pr.read, pr.total)
		}
	}
	return n, err
}

// deleteEntries deletes all listed entries. Folders are expanded recursively
// using ListObjects before deletion. After completion it returns a deleteMsg
// so the browser re-fetches the current prefix.
func (m rootModel) deleteEntries(bucket, prefix string, entries []bucketEntry) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		for _, e := range entries {
			if e.isDir {
				// Recursively list and delete everything under this prefix.
				objectsCh := m.minioClient.ListObjects(ctx, bucket, minio.ListObjectsOptions{
					Prefix:    e.fullKey,
					Recursive: true,
				})
				for obj := range objectsCh {
					if obj.Err != nil {
						return errMsg{fmt.Errorf("listing for delete %s: %w", obj.Key, obj.Err)}
					}
					if err := m.minioClient.RemoveObject(ctx, bucket, obj.Key, minio.RemoveObjectOptions{}); err != nil {
						return errMsg{fmt.Errorf("deleting %s: %w", obj.Key, err)}
					}
				}
			} else {
				if err := m.minioClient.RemoveObject(ctx, bucket, e.fullKey, minio.RemoveObjectOptions{}); err != nil {
					return errMsg{fmt.Errorf("deleting %s: %w", e.fullKey, err)}
				}
			}
		}
		return deleteMsg{bucket: bucket, prefix: prefix}
	}
}

// downloadFiles downloads one or more objects to a local directory, keeping
// the key path relative to the browser's current prefix. Each file is
// streamed to a ".part" temp file and renamed into place only when complete,
// so an interrupted download never leaves a partial file. Progress and
// completion are reported via teaProgram.Send() (same goroutine pattern as
// uploadFile). Existing local files are overwritten.
func (m rootModel) downloadFiles(bucket, prefix string, entries []bucketEntry, destDir string) tea.Cmd {
	return func() tea.Msg {
		dir := expandHome(destDir)
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return errMsg{fmt.Errorf("create download dir: %w", err)}
		}
		mc := m.minioClient

		go func() {
			downloaded, failed := 0, 0
			var firstErr error
			for i, e := range entries {
				rel := safeRelPath(strings.TrimPrefix(e.fullKey, prefix))
				dest := filepath.Join(dir, rel)
				total := e.size
				// Notify immediately so the overlay shows total size before reads begin.
				teaProgram.Send(downloadProgressMsg{filename: e.name, total: total, fileNum: i + 1, fileTotal: len(entries)})
				report := func(read, total int64) {
					teaProgram.Send(downloadProgressMsg{filename: e.name, bytesRead: read, total: total, fileNum: i + 1, fileTotal: len(entries)})
				}
				if err := downloadOne(mc, bucket, e.fullKey, dest, total, report); err != nil {
					failed++
					if firstErr == nil {
						firstErr = err
					}
					continue
				}
				downloaded++
			}

			if downloaded == 0 {
				if firstErr != nil {
					teaProgram.Send(errMsg{firstErr})
				} else {
					teaProgram.Send(downloadProgressMsg{done: true, summary: "Nothing to download"})
				}
				return
			}
			summary := fmt.Sprintf("Downloaded %d file(s) → %s", downloaded, dir)
			if failed > 0 {
				summary += fmt.Sprintf(" (%d failed)", failed)
			}
			teaProgram.Send(downloadProgressMsg{done: true, summary: summary})
		}()

		return nil
	}
}

// downloadOne fetches a single object and writes it to dest via a ".part"
// temp file that is renamed into place only when complete, so an interrupted
// download never leaves a partial file. report receives byte progress.
func downloadOne(mc *minio.Client, bucket, key, dest string, total int64, report func(read, total int64)) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	obj, err := mc.GetObject(ctx, bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return fmt.Errorf("download %s: %w", key, err)
	}
	defer func() { _ = obj.Close() }()

	if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
		return fmt.Errorf("create directory for %s: %w", key, err)
	}
	tmp := dest + ".part"
	f, err := os.Create(tmp) // #nosec G304 -- dest is inside the download dir, see safeRelPath
	if err != nil {
		return fmt.Errorf("create %s: %w", tmp, err)
	}

	pr := &progressReader{r: obj, total: total, report: report}
	_, copyErr := io.Copy(f, pr)
	_ = f.Close()
	if copyErr != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("download %s: %w", key, copyErr)
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("save %s: %w", dest, err)
	}
	return nil
}
