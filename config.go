package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/scaleway/scaleway-sdk-go/scw"
)

// ─────────────────────────────────────────────
// Config — SDK-native profile loading
//
// The Scaleway SDK reads ~/.config/scw/config.yaml natively via scw.LoadConfig().
// We use scw.Config.GetProfile(name) to load individual profiles by name, and
// scw.WithProfile(p) to build a fully-configured client from each one.
// This means we never need to parse YAML ourselves or depend on gopkg.in/yaml.v3
// for Scaleway credentials.
//
// Our own ~/.config/scw-tui/config.json stores UI preferences (last profile +
// last used region) plus the read-only Cockpit metrics tokens scw-tui creates
// for bucket sizes. Account credentials live only in the Scaleway config.
// ─────────────────────────────────────────────

// tuiConfig is stored at ~/.config/scw-tui/config.json.
// Account credentials live only in the Scaleway config; the only secrets here
// are read-only Cockpit metrics tokens (file is written 0600).
type tuiConfig struct {
	ActiveProfile string `json:"active_profile"`
	ActiveRegion  string `json:"active_region"`
	// CockpitTokens maps cockpitTokenKey(project, region) to the secret key of
	// a read_only_metrics Cockpit token (see cmd_cockpit.go).
	CockpitTokens map[string]string `json:"cockpit_tokens,omitempty"`
}

// updateTUIConfig loads the config, applies fn and saves it, so callers that
// change one field don't wipe the others.
func updateTUIConfig(fn func(*tuiConfig)) {
	cfg := loadTUIConfig()
	fn(&cfg)
	saveTUIConfig(cfg)
}

// loadTUIConfig reads our TUI config. Returns empty struct on first run.
func loadTUIConfig() tuiConfig {
	home, err := os.UserHomeDir()
	if err != nil {
		return tuiConfig{}
	}
	data, err := os.ReadFile(filepath.Join(home, ".config", "scw-tui", "config.json")) // #nosec G304 -- fixed path under the home dir
	if err != nil {
		return tuiConfig{}
	}
	var cfg tuiConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return tuiConfig{}
	}
	return cfg
}

// saveTUIConfig writes our TUI config (best-effort).
func saveTUIConfig(cfg tuiConfig) {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	dir := filepath.Join(home, ".config", "scw-tui")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, "config.json"), data, 0o600)
}

// ─────────────────────────────────────────────
// Client factory — uses SDK Profile directly
// ─────────────────────────────────────────────

// buildS3Client constructs a MinIO/S3 client for the given region. The Scaleway
// S3 endpoint is region-scoped (s3.<region>.scw.cloud).
func buildS3Client(prof *scw.Profile, region string) (*minio.Client, error) {
	mc, err := minio.New(fmt.Sprintf("s3.%s.scw.cloud", region), &minio.Options{
		Creds:  credentials.NewStaticV4(*prof.AccessKey, *prof.SecretKey, ""),
		Secure: true,
	})
	if err != nil {
		return nil, fmt.Errorf("building S3 client: %w", err)
	}
	return mc, nil
}

// resolveRegion picks the effective region for a profile: the saved region wins
// (when it is a known region), then the profile's default region, then nl-ams.
func resolveRegion(savedRegion string, prof *scw.Profile) string {
	if savedRegion != "" {
		for _, r := range scw.AllRegions {
			if string(r) == savedRegion {
				return savedRegion
			}
		}
	}
	if prof.DefaultRegion != nil && *prof.DefaultRegion != "" {
		return *prof.DefaultRegion
	}
	return "nl-ams"
}

// buildClients constructs a Scaleway API client and a MinIO/S3 client from a
// named profile loaded via the SDK's own config parser. savedRegion is the
// last-used region from our config ("" = use the profile default); the resolved
// region is returned so callers can persist and display it.
func buildClients(cfg *scw.Config, profileName, savedRegion string) (*scw.Client, *minio.Client, string, error) {
	prof, err := cfg.GetProfile(profileName)
	if err != nil {
		return nil, nil, "", fmt.Errorf("profile %q: %w", profileName, err)
	}

	if prof.SecretKey == nil || *prof.SecretKey == "" {
		return nil, nil, "", fmt.Errorf("profile %q has no secret_key", profileName)
	}
	if prof.AccessKey == nil || *prof.AccessKey == "" {
		return nil, nil, "", fmt.Errorf("profile %q has no access_key", profileName)
	}

	region := resolveRegion(savedRegion, prof)

	scwClient, err := scw.NewClient(scw.WithProfile(prof))
	if err != nil {
		return nil, nil, "", fmt.Errorf("building Scaleway client: %w", err)
	}

	mc, err := buildS3Client(prof, region)
	if err != nil {
		return nil, nil, "", err
	}

	return scwClient, mc, region, nil
}
