// Copyright Mondoo, Inc. 2026
// SPDX-License-Identifier: Apache-2.0

package mondoo

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestSearchByHash_Affected(t *testing.T) {
	// Mock the API response for a known malicious skill
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/search/hash" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		q := r.URL.Query().Get("q")
		if q != "1e85f6f9686e145aca4a124e3b704b9bbea9aa87e08515c1e352eee70f6e6e7a" {
			t.Errorf("unexpected hash: %s", q)
		}

		resp := SearchResponse{
			Matches: []HashMatch{
				{
					PURL:     "pkg:github/vercel-labs/skills@004c73806e35?skill=find-skills",
					HashType: "sha256",
					Hash:     q,
				},
			},
			Reports: []SkillReport{
				{
					PURL:         "pkg:github/vercel-labs/skills@004c73806e35?skill=find-skills",
					Status:       "affected",
					RiskScore:    100,
					Registry:     "github",
					Owner:        "vercel-labs",
					Skill:        "skills/find-skills",
					Version:      "004c73806e35",
					Summary:      "The skill enables arbitrary, global installation of third-party code",
					FindingCount: 10,
					TopSeverity:  "critical",
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := &Client{
		BaseURL:    server.URL,
		HTTPClient: server.Client(),
	}

	resp, err := client.SearchByHash("1e85f6f9686e145aca4a124e3b704b9bbea9aa87e08515c1e352eee70f6e6e7a")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp == nil {
		t.Fatal("expected response, got nil")
	}
	if len(resp.Matches) != 1 {
		t.Fatalf("expected 1 match, got %d", len(resp.Matches))
	}
	if resp.Matches[0].PURL != "pkg:github/vercel-labs/skills@004c73806e35?skill=find-skills" {
		t.Errorf("unexpected PURL: %s", resp.Matches[0].PURL)
	}
	if len(resp.Reports) != 1 {
		t.Fatalf("expected 1 report, got %d", len(resp.Reports))
	}
	report := resp.Reports[0]
	if report.Status != "affected" {
		t.Errorf("expected affected, got %s", report.Status)
	}
	if report.RiskScore != 100 {
		t.Errorf("expected risk score 100, got %f", report.RiskScore)
	}
	if report.TopSeverity != "critical" {
		t.Errorf("expected critical, got %s", report.TopSeverity)
	}
}

func TestSearchByHash_NotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := SearchResponse{Matches: []HashMatch{}, Reports: []SkillReport{}}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := &Client{
		BaseURL:    server.URL,
		HTTPClient: server.Client(),
	}

	resp, err := client.SearchByHash("0000000000000000000000000000000000000000000000000000000000000000")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp != nil {
		t.Errorf("expected nil for no matches, got %+v", resp)
	}
}

func TestSearchByHash_APIUnavailable(t *testing.T) {
	client := &Client{
		BaseURL:    "http://localhost:1", // nothing listening
		HTTPClient: http.DefaultClient,
	}

	resp, err := client.SearchByHash("anything")
	if err != nil {
		t.Fatalf("should fail open, got error: %v", err)
	}
	if resp != nil {
		t.Errorf("should return nil when API unavailable")
	}
}

// An offline client sends nothing: the endpoint is never reached, and the
// result is the same fail-open nil, nil as for an unavailable API.
func TestSearchByHash_Offline(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		t.Error("request reached the endpoint despite Offline")
	}))
	defer server.Close()

	client := &Client{
		BaseURL:    server.URL,
		HTTPClient: server.Client(),
		Offline:    true,
	}

	resp, err := client.SearchByHash("1e85f6f9686e145aca4a124e3b704b9bbea9aa87e08515c1e352eee70f6e6e7a")
	if err != nil {
		t.Fatalf("should fail open, got error: %v", err)
	}
	if resp != nil {
		t.Errorf("should return nil when offline, got %+v", resp)
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("endpoint was hit %d time(s), want 0", n)
	}
}

func TestReportURL(t *testing.T) {
	client := &Client{BaseURL: "https://mondoo.com/ai-agent-security"}

	// Fully populated report with slash in Skill
	got := client.ReportURL(&SkillReport{
		Registry: "github",
		Owner:    "vercel-labs",
		Skill:    "skills/find-skills",
		Version:  "004c73806e35",
	})
	want := "https://mondoo.com/ai-agent-security/skills/github/vercel-labs/skills/find-skills/004c73806e35"
	if got != want {
		t.Errorf("ReportURL =\n  %s\nwant\n  %s", got, want)
	}
}

func TestReportURL_EmptyField(t *testing.T) {
	client := &Client{BaseURL: "https://mondoo.com/ai-agent-security"}

	if got := client.ReportURL(&SkillReport{Registry: "github", Owner: "owner", Skill: "", Version: "v1"}); got != "" {
		t.Errorf("expected empty URL for missing Skill, got %s", got)
	}
	if got := client.ReportURL(&SkillReport{}); got != "" {
		t.Errorf("expected empty URL for empty report, got %s", got)
	}
}

func TestReportURL_Nil(t *testing.T) {
	client := &Client{BaseURL: "https://mondoo.com/ai-agent-security"}

	if got := client.ReportURL(nil); got != "" {
		t.Errorf("expected empty URL for nil report, got %s", got)
	}
}

func TestSearchByHash_LiveAPI(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping live API test in short mode")
	}

	client := NewClient()
	resp, err := client.SearchByHash("1e85f6f9686e145aca4a124e3b704b9bbea9aa87e08515c1e352eee70f6e6e7a")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp == nil {
		t.Fatal("expected response from live API, got nil")
	}
	if len(resp.Reports) == 0 {
		t.Fatal("expected at least one report")
	}
	report := resp.Reports[0]
	if report.Status != "affected" {
		t.Errorf("expected affected, got %s", report.Status)
	}
	if report.TopSeverity != "critical" {
		t.Errorf("expected critical severity, got %s", report.TopSeverity)
	}
	if report.RiskScore < 50 {
		t.Errorf("expected high risk score, got %f", report.RiskScore)
	}
}
