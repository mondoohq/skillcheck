// Copyright Mondoo, Inc. 2026
// SPDX-License-Identifier: Apache-2.0

package reporter

import (
	"bytes"
	"strings"
	"testing"
)

// HasCriticalOrHigh decides the scan's exit code (1 when true), which is what
// CI gates on.
func TestHasCriticalOrHigh(t *testing.T) {
	scan := func(severities ...string) *ScanResult {
		var skills []SkillResult
		for _, s := range severities {
			skills = append(skills, SkillResult{Name: "s", TopSeverity: s})
		}
		// A second agent with no skills checks that every agent is looked at.
		return &ScanResult{Agents: []AgentResult{{Platform: "empty"}, {Platform: "a", Skills: skills}}}
	}

	tests := []struct {
		name string
		scan *ScanResult
		want bool
	}{
		{"no agents", &ScanResult{}, false},
		{"agents without skills", scan(), false},
		{"critical", scan("critical"), true},
		{"high", scan("high"), true},
		{"medium", scan("medium"), false},
		{"low", scan("low"), false},
		// Fail-open: a skill the database has not analyzed has no severity.
		{"unknown skill", scan(""), false},
		{"one high among clean skills", scan("", "low", "high", "medium"), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.scan.HasCriticalOrHigh(); got != tt.want {
				t.Errorf("HasCriticalOrHigh() = %v, want %v", got, tt.want)
			}
		})
	}
}

// Spec findings are reported, but the exit code stays on the risk database:
// a malformed skill is not a malicious one, and the scan fails open.
func TestSpecFindingsDoNotFailTheScan(t *testing.T) {
	r := &ScanResult{Agents: []AgentResult{{Platform: "a", Skills: []SkillResult{{
		Name: "s",
		Spec: []SpecFinding{{UID: "skill-frontmatter-valid", Severity: "high"}},
	}}}}}
	if r.HasCriticalOrHigh() {
		t.Fatal("a high-severity spec finding failed the scan")
	}
	if got := r.SkillsWithSpecFindings(); got != 1 {
		t.Fatalf("SkillsWithSpecFindings() = %d, want 1", got)
	}
}

// A skipped skill, one the database was never asked about, has no severity, so
// it never fails the scan. It is counted, so the report can say it was not
// checked.
func TestSkippedSkillsDoNotFailTheScan(t *testing.T) {
	r := &ScanResult{Agents: []AgentResult{{Platform: "a", Skills: []SkillResult{{
		Name:   "s",
		Status: "skipped",
	}}}}}
	if r.HasCriticalOrHigh() {
		t.Fatal("a skipped skill failed the scan")
	}
	if got := r.SkillsNotChecked(); got != 1 {
		t.Fatalf("SkillsNotChecked() = %d, want 1", got)
	}

	// Only skills the lookup did run: none of them was skipped.
	looked := &ScanResult{Agents: []AgentResult{{Platform: "a", Skills: []SkillResult{
		{Name: "u", Status: "unknown"},
		{Name: "x", Status: "affected", TopSeverity: "medium"},
	}}}}
	if got := looked.SkillsNotChecked(); got != 0 {
		t.Fatalf("SkillsNotChecked() = %d, want 0 for unknown and affected skills", got)
	}
}

// The scan fails open, so an unknown skill renders as clean (a green check). A
// skill whose lookup was skipped must not: it gets its own icon and a label,
// and the summary says how many were not checked.
func TestCLIReportMarksSkippedSkills(t *testing.T) {
	var out bytes.Buffer
	rep := &CLIReporter{Writer: &out, NoColor: true}
	scan := &ScanResult{Agents: []AgentResult{{Platform: "a", Skills: []SkillResult{
		{Name: "skipped-skill", Hash: strings.Repeat("a", 64), Status: "skipped"},
		{Name: "unknown-skill", Hash: strings.Repeat("b", 64), Status: "unknown"},
	}}}}
	if err := rep.Report(scan); err != nil {
		t.Fatal(err)
	}
	report := out.String()

	lineOf := func(name string) string {
		for _, line := range strings.Split(report, "\n") {
			if strings.Contains(line, name) {
				return line
			}
		}
		t.Fatalf("no line for %s in:\n%s", name, report)
		return ""
	}
	skipped := lineOf("skipped-skill")
	if !strings.Contains(skipped, "○") || !strings.Contains(skipped, "(not checked)") || strings.Contains(skipped, "✓") {
		t.Errorf("skipped skill line = %q, want ○ and (not checked), no ✓", skipped)
	}
	unknown := lineOf("unknown-skill")
	if !strings.Contains(unknown, "✓") || strings.Contains(unknown, "(not checked)") {
		t.Errorf("unknown skill line = %q, want ✓ and no (not checked)", unknown)
	}
	if !strings.Contains(report, "not checked against the Mondoo database") {
		t.Errorf("summary does not count the skipped skill:\n%s", report)
	}
}
