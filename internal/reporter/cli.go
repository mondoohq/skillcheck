// Copyright Mondoo, Inc. 2026
// SPDX-License-Identifier: Apache-2.0

package reporter

import (
	"fmt"
	"io"
	"strings"

	"go.mondoo.com/skillcheck/internal/ui"
)

// CLIReporter writes scan results as terminal output, colored when Writer is a
// terminal and NoColor is unset.
type CLIReporter struct {
	Writer  io.Writer
	NoColor bool
	Verbose bool

	styles *ui.Styles
}

func (r *CLIReporter) Report(result *ScanResult) error {
	if len(result.Agents) == 0 {
		fmt.Fprintln(r.Writer, "No AI agents detected.")
		return nil
	}

	fmt.Fprintf(r.Writer, "Detected %d agent(s)\n\n", len(result.Agents))

	for _, agent := range result.Agents {
		r.printAgent(&agent)
	}

	// Summary
	fmt.Fprintln(r.Writer, strings.Repeat("─", 60))
	fmt.Fprintf(r.Writer, "Summary: %d skill(s), %d plugin(s), %d MCP server(s)\n",
		result.TotalSkills(), result.TotalPlugins(), result.TotalMCPServers())
	if n := result.SkillsWithSpecFindings(); n > 0 {
		fmt.Fprintf(r.Writer, "%s %d skill(s) do not follow the Agent Skills specification (https://agentskills.io/specification)\n",
			r.colorize("!", "yellow"), n)
	}
	if n := result.SkillsNotChecked(); n > 0 {
		fmt.Fprintf(r.Writer, "%s %d skill(s) not checked against the Mondoo database (offline)\n",
			r.colorize("!", "yellow"), n)
	}

	if result.HasCriticalOrHigh() {
		fmt.Fprintln(r.Writer, r.colorize("FAIL", "red")+" — critical or high-risk findings detected")
	} else {
		fmt.Fprintln(r.Writer, r.colorize("PASS", "green")+" — no critical or high-risk findings")
	}

	return nil
}

func (r *CLIReporter) printAgent(agent *AgentResult) {
	fmt.Fprintf(r.Writer, "%s %s\n", r.colorize("●", "cyan"), r.colorize(agent.Platform, "bold"))
	fmt.Fprintf(r.Writer, "  %s\n", r.colorize(agent.ConfigPath, "dim"))

	if len(agent.Skills) > 0 {
		fmt.Fprintf(r.Writer, "  Skills (%d):\n", len(agent.Skills))
		for _, skill := range agent.Skills {
			icon := r.colorize("✓", "green")
			if skill.Status == "affected" {
				icon = r.severityIcon(skill.TopSeverity)
			}
			hashSuffix := ""
			if skill.Hash != "" {
				hashSuffix = " " + r.colorize(skill.Hash[:12], "dim")
			}
			if skill.Status == "skipped" {
				// The lookup did not run, so do not show a clean check.
				icon = r.colorize("○", "dim")
				hashSuffix += " " + r.colorize("(not checked)", "dim")
			}
			fmt.Fprintf(r.Writer, "    %s %s%s\n", icon, skill.Name, hashSuffix)

			if skill.Status == "affected" {
				fmt.Fprintf(r.Writer, "      %s %s\n",
					r.severityBadge(skill.TopSeverity), skill.Summary)
				if skill.URL != "" {
					fmt.Fprintf(r.Writer, "      %s\n", r.colorize(skill.URL, "dim"))
				}
			} else if r.Verbose && skill.URL != "" {
				fmt.Fprintf(r.Writer, "      %s\n", r.colorize(skill.URL, "dim"))
			}
			for _, f := range skill.Spec {
				label := f.Severity
				if f.Warning {
					label = "warning"
				}
				fmt.Fprintf(r.Writer, "      %s %s %s\n",
					r.colorize("spec", "yellow"), f.Title, r.colorize("("+label+")", "dim"))
			}
		}
	}

	if len(agent.Plugins) > 0 {
		fmt.Fprintf(r.Writer, "  Plugins (%d):\n", len(agent.Plugins))
		for _, p := range agent.Plugins {
			enabled := r.colorize("✓", "green")
			if !p.Enabled {
				enabled = r.colorize("○", "dim")
			}
			ver := ""
			if p.Version != "" {
				ver = " v" + p.Version
			}
			fmt.Fprintf(r.Writer, "    %s %s%s\n", enabled, p.Name, ver)
		}
	}

	if len(agent.MCPServers) > 0 {
		fmt.Fprintf(r.Writer, "  MCP Servers (%d):\n", len(agent.MCPServers))
		for _, s := range agent.MCPServers {
			detail := s.Command
			if detail == "" {
				detail = s.URL
			}
			if detail != "" {
				fmt.Fprintf(r.Writer, "    → %s (%s)\n", s.Name, detail)
			} else {
				fmt.Fprintf(r.Writer, "    → %s\n", s.Name)
			}
		}
	}

	if len(agent.Rules) > 0 {
		fmt.Fprintf(r.Writer, "  Rules (%d):\n", len(agent.Rules))
		for _, rule := range agent.Rules {
			hashSuffix := ""
			if rule.Hash != "" {
				hashSuffix = " " + r.colorize(rule.Hash[:12], "dim")
			}
			agent := ""
			if rule.Agent != "" {
				agent = " " + r.colorize("("+rule.Agent+")", "dim")
			}
			fmt.Fprintf(r.Writer, "    → %s%s%s\n", rule.Name, agent, hashSuffix)
		}
	}

	fmt.Fprintln(r.Writer)
}

func (r *CLIReporter) colorize(text, style string) string {
	if r.styles == nil {
		r.styles = ui.NewStyles(r.Writer, r.NoColor)
	}
	st := r.styles
	switch style {
	case "red":
		return st.Bad.Render(text)
	case "green":
		return st.OK.Render(text)
	case "yellow":
		return st.Warn.Render(text)
	case "cyan":
		return st.Accent.Render(text)
	case "bold":
		return st.Bold.Render(text)
	case "dim":
		return st.Dim.Render(text)
	default:
		return text
	}
}

func (r *CLIReporter) severityIcon(severity string) string {
	switch severity {
	case "critical":
		return r.colorize("✗", "red")
	case "high":
		return r.colorize("✗", "red")
	case "medium":
		return r.colorize("!", "yellow")
	case "low":
		return r.colorize("~", "yellow")
	default:
		return r.colorize("✓", "green")
	}
}

func (r *CLIReporter) severityBadge(severity string) string {
	upper := strings.ToUpper(severity)
	switch severity {
	case "critical", "high":
		return r.colorize("["+upper+"]", "red")
	case "medium", "low":
		return r.colorize("["+upper+"]", "yellow")
	default:
		return "[" + upper + "]"
	}
}
