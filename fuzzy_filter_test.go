package main

import "testing"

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
