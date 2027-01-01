package main

import (
	"strings"
	"testing"
)

func TestFuzzyMatch(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		query string
		want  bool
	}{
		{name: "empty query", text: "web-data", query: "", want: true},
		{name: "substring", text: "web-data", query: "web", want: true},
		{name: "case insensitive", text: "Web-Data", query: "WEB", want: true},
		{name: "subsequence", text: "web-data", query: "wd", want: true},
		{name: "non contiguous", text: "production-server", query: "psrv", want: true},
		{name: "out of order", text: "web-data", query: "dw", want: false},
		{name: "query too long", text: "web", query: "web-data", want: false},
		{name: "empty text", text: "", query: "x", want: false},
		{name: "unicode", text: "Äpfel", query: "äpf", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fuzzyMatch(tt.text, tt.query); got != tt.want {
				t.Fatalf("fuzzyMatch(%q, %q) = %v, want %v", tt.text, tt.query, got, tt.want)
			}
		})
	}
}

func TestFuzzyMatchAny(t *testing.T) {
	if !fuzzyMatchAny("db", "web-1", "db-1") {
		t.Fatal("second field should match")
	}
	if fuzzyMatchAny("wd", "web-1", "db-2") {
		t.Fatal("query must not span fields")
	}
}

func TestHighlightMatch(t *testing.T) {
	tests := []struct {
		name   string
		text   string
		needle string
	}{
		{name: "substring", text: "Web-Data", needle: "web"},
		{name: "fuzzy fallback", text: "web-data", needle: "wd"},
		{name: "unicode", text: "Äpfel", needle: "äpf"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := highlightMatch(tt.text, tt.needle)
			if plain := stripANSI(got); plain != tt.text {
				t.Fatalf("highlightMatch changed visible text: got %q, want %q", plain, tt.text)
			}
			if !strings.Contains(got, "\x1b[") {
				t.Fatal("highlightMatch did not emit an ANSI highlight")
			}
		})
	}
	if got := highlightMatch("web-data", "xyz"); got != "web-data" {
		t.Fatalf("non-match should be unchanged, got %q", got)
	}
}

func TestFuzzyFilters(t *testing.T) {
	t.Run("buckets", func(t *testing.T) {
		m := rootModel{buckets: []bucket{{name: "web-data"}, {name: "assets"}}, bucketFilter: "wd"}
		got := m.filteredBuckets()
		if len(got) != 1 || got[0].name != "web-data" {
			t.Fatalf("filtered buckets = %v, want web-data", got)
		}
	})

	t.Run("servers use any field", func(t *testing.T) {
		m := rootModel{servers: []instanceServer{
			{id: "1", name: "production-server", zone: "fr-par-1"},
			{id: "2", name: "database", zone: "nl-ams-1"},
		}, instFilter: "psrv"}
		got := m.filteredServers()
		if len(got) != 1 || got[0].id != "1" {
			t.Fatalf("filtered servers = %v, want production-server", got)
		}
	})

	t.Run("volumes and snapshots", func(t *testing.T) {
		m := rootModel{
			volumes:   []volumeItem{{name: "web-data"}, {name: "assets"}},
			snapshots: []snapshotItem{{name: "web-data-backup"}, {name: "other"}},
			volFilter: "wd",
		}
		if got := m.filteredVolumes(); len(got) != 1 || got[0].name != "web-data" {
			t.Fatalf("filtered volumes = %v, want web-data", got)
		}
		if got := m.filteredSnapshots(); len(got) != 1 || got[0].name != "web-data-backup" {
			t.Fatalf("filtered snapshots = %v, want web-data-backup", got)
		}
	})

	t.Run("registry", func(t *testing.T) {
		m := rootModel{
			registryNamespaces: []registryNamespace{{name: "web-api"}, {name: "assets"}},
			registryFilter:     "wapi",
			regBrowserImages:   []registryImage{{name: "web-api"}, {name: "assets"}},
			regBrowserFilter:   "wapi",
		}
		if got := m.filteredRegistryNamespaces(); len(got) != 1 || got[0].name != "web-api" {
			t.Fatalf("filtered namespaces = %v, want web-api", got)
		}
		if got := m.filteredRegistryImages(); len(got) != 1 || got[0].name != "web-api" {
			t.Fatalf("filtered images = %v, want web-api", got)
		}
		img := registryImage{tags: []registryTag{{name: "v1.2.0"}, {name: "latest"}}}
		m.regTagFilter = "v20"
		if got := m.filteredRegistryTags(img); len(got) != 1 || got[0].name != "v1.2.0" {
			t.Fatalf("filtered tags = %v, want v1.2.0", got)
		}
	})

	t.Run("identifiers use substring matching", func(t *testing.T) {
		m := rootModel{
			servers:    []instanceServer{{id: "1", publicIP: "203.0.113.20"}, {id: "2", publicIP: "198.51.100.1"}},
			instFilter: "23.2",
		}
		if got := m.filteredServers(); len(got) != 0 {
			t.Fatalf("fuzzy IP query matched unrelated address: %v", got)
		}
		m.instFilter = "203.0.113"
		if got := m.filteredServers(); len(got) != 1 || got[0].id != "1" {
			t.Fatalf("substring IP query = %v, want server 1", got)
		}

		m.fips = []fipItem{{id: "f1", address: "203.0.113.20"}, {id: "f2", address: "198.51.100.1"}}
		m.fipFilter = "23.2"
		if got := m.filteredFIPs(); len(got) != 0 {
			t.Fatalf("fuzzy FIP query matched unrelated address: %v", got)
		}

		m.secBrowserVersions = []secretVersion{{revision: 123}, {revision: 124}}
		m.secBrowserFilter = "13"
		if got := m.filteredSecretVersions(); len(got) != 0 {
			t.Fatalf("fuzzy revision query matched revision 123: %v", got)
		}

		m.iamAPIKeys = []iamAPIKey{{accessKey: "abcdef123456"}, {accessKey: "zzz"}}
		m.iamFilter = "ace"
		if got := m.filteredIAMAPIKeys(); len(got) != 0 {
			t.Fatalf("fuzzy API-key query matched access key: %v", got)
		}

		m.iamLogs = []iamLog{{resourceID: "3f2a9c1e-7b4d-4e21-9a0c-5d6e7f8a9b0c"}}
		m.iamFilter = "face"
		if got := m.filteredIAMLogs(); len(got) != 0 {
			t.Fatalf("fuzzy resource-ID query matched UUID: %v", got)
		}
	})

	t.Run("secrets and versions", func(t *testing.T) {
		m := rootModel{
			secrets:            []secretItem{{name: "my-config"}, {name: "other"}},
			secretFilter:       "cfg",
			secBrowserVersions: []secretVersion{{revision: 12, description: "production config"}, {revision: 13}},
			secBrowserFilter:   "pcfg",
		}
		if got := m.filteredSecrets(); len(got) != 1 || got[0].name != "my-config" {
			t.Fatalf("filtered secrets = %v, want my-config", got)
		}
		if got := m.filteredSecretVersions(); len(got) != 1 || got[0].revision != 12 {
			t.Fatalf("filtered secret versions = %v, want revision 12", got)
		}
	})
}
