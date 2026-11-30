// Copyright Mondoo, Inc. 2026
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"go.mondoo.com/skillcheck/internal/engine"
	"go.mondoo.com/skillcheck/internal/hasher"
	"go.mondoo.com/skillcheck/internal/mondoo"
	"go.mondoo.com/skillcheck/internal/reporter"
	"go.mondoo.com/skillcheck/internal/ui"
	"go.mondoo.com/skillcheck/internal/validate"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

const logo = `    _   _ _ _    _           _
 __| |_(_) | |__| |_  ___ __| |__
(_-< / / | | / _| ' \/ -_) _| / /
/__/_\_\_|_|_\__|_||_\___\__|_\_\`

func main() {
	var jsonOutput bool
	var noColor bool
	var verbose bool
	var offline bool
	var project string

	rootCmd := &cobra.Command{
		Use:   "skillcheck",
		Short: "AI agent skill security scanner",
		Long:  colorLogo(false) + "\n\nDetects locally installed AI agent skills, computes SHA-256\nchecksums, and queries the Mondoo AI Agent Security database\nfor known threats.",
		RunE: func(cmd *cobra.Command, args []string) error {
			// Detect NO_COLOR environment variable
			if _, ok := os.LookupEnv("NO_COLOR"); ok {
				noColor = true
			}

			// Detect SKILLCHECK_OFFLINE environment variable
			if _, ok := os.LookupEnv("SKILLCHECK_OFFLINE"); ok {
				offline = true
			}

			return runScan(jsonOutput, noColor, verbose, offline, project)
		},
		SilenceUsage: true,
	}

	rootCmd.Flags().BoolVar(&jsonOutput, "json", false, "Output results as JSON")
	rootCmd.Flags().BoolVar(&noColor, "no-color", false, "Disable colored output")
	rootCmd.Flags().BoolVar(&verbose, "verbose", false, "Show detailed output including hashes and URLs")
	rootCmd.Flags().BoolVar(&offline, "offline", false, "Scan without querying the Mondoo database (nothing is sent over the network)")
	rootCmd.Flags().StringVar(&project, "project", "", "Also scan a project directory: its skills (including .skill packages) and agent instruction files such as AGENTS.md and CLAUDE.md")

	rootCmd.AddCommand(newValidateCmd())

	rootCmd.Version = version
	rootCmd.SetVersionTemplate("skillcheck {{ .Version }} (commit: " + commit + ", built: " + date + ")\n")

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

// colorLogo renders the logo for stdout, colored when stdout is a terminal.
func colorLogo(noColor bool) string {
	st := ui.NewStyles(os.Stdout, noColor)
	return st.Accent.Render(logo) + "\n  " + st.Dim.Render("mondoo™")
}

// agentDef defines an AI agent and its MQL queries.
// ConfigDir is relative to home directory.
type agentDef struct {
	Platform   string
	Resource   string // MQL resource name (e.g., "claude.code")
	ConfigDir  string // config dir relative to home (e.g., ".claude")
	Skills     string // query suffix for skills (with field selection)
	Plugins    string // query suffix for plugins
	MCPServers string // query suffix for MCP servers
	Rules      string // query suffix for rules
}

var agents = []agentDef{
	// Tier 1: Full support (skills, plugins, MCP servers)
	{
		Platform:   "Claude Code",
		Resource:   "claude.code",
		ConfigDir:  ".claude",
		Skills:     "skills { name description content source }",
		Plugins:    "plugins { name version enabled }",
		MCPServers: "mcpServers { name }",
	},
	{
		Platform:   "OpenAI Codex",
		Resource:   "openai.codex",
		ConfigDir:  ".codex",
		Skills:     "skills { name description content source }",
		Plugins:    "plugins { name version }",
		MCPServers: "mcpServers { name url }",
	},

	// Tier 2: MCP servers, rules, extensions
	{
		Platform:   "Cursor",
		Resource:   "cursor",
		ConfigDir:  ".cursor",
		Skills:     "skills { name description content source }",
		MCPServers: "mcpServers { name command url }",
		Rules:      "rules { name content source }",
	},
	{
		Platform:   "GitHub Copilot",
		Resource:   "github.copilot",
		ConfigDir:  ".config/github-copilot",
		Skills:     "skills { name description content source }",
		MCPServers: "mcpServers { name type command }",
	},
	{
		Platform:  "Goose",
		Resource:  "goose",
		ConfigDir: ".config/goose",
		Skills:    "skills { name description content source }",
		Plugins:   "extensions { name enabled type description }", // Goose calls them "extensions"
	},
	{
		Platform:   "Gemini CLI",
		Resource:   "gemini",
		ConfigDir:  ".gemini",
		Skills:     "skills { name description content source }",
		MCPServers: "mcpServers { name command }",
	},
	{
		Platform:   "Windsurf",
		Resource:   "windsurf",
		ConfigDir:  ".codeium/windsurf",
		Skills:     "skills { name description content source }",
		Rules:      "rules { name content source }",
		MCPServers: "mcpServers { name command }",
	},
	// Tier 3: Skill-only agents
	{
		Platform:  "Roo",
		Resource:  "roo",
		ConfigDir: ".roo",
		Skills:    "skills { name description content source }",
	},
	{
		Platform:  "Cline",
		Resource:  "cline",
		ConfigDir: ".cline",
		Skills:    "skills { name description content source }",
	},
	{
		Platform:  "Kiro",
		Resource:  "kiro",
		ConfigDir: ".kiro",
		Skills:    "skills { name description content source }",
	},
	{
		Platform:  "Continue",
		Resource:  "continuedev",
		ConfigDir: ".continue",
		Skills:    "skills { name description content source }",
	},
	{
		Platform:  "Trae",
		Resource:  "trae",
		ConfigDir: ".trae",
		Skills:    "skills { name description content source }",
	},
	{
		Platform:  "OpenCode",
		Resource:  "opencode",
		ConfigDir: ".config/opencode",
		Skills:    "skills { name description content source }",
	},
	{
		Platform:  "Pi",
		Resource:  "pi",
		ConfigDir: ".pi/agent",
		Skills:    "skills { name description content source }",
	},
	{
		Platform:  "Mistral Vibe",
		Resource:  "mistral.vibe",
		ConfigDir: ".vibe",
		Skills:    "skills { name description content source }",
	},
	{
		Platform:  "Antigravity",
		Resource:  "antigravity",
		ConfigDir: ".gemini/antigravity",
		Skills:    "skills { name description content source }",
	},
	{
		Platform:  "OpenClaw",
		Resource:  "openclaw",
		ConfigDir: ".openclaw",
		Skills:    "skills { name description content source }",
	},
	{
		Platform:  "IBM Bob",
		Resource:  "ibm.bob",
		ConfigDir: ".bob",
		Skills:    "skills { name description content source }",
	},
	{
		Platform:  "Snowflake Cortex",
		Resource:  "snowflake.cortex",
		ConfigDir: ".snowflake/cortex",
		Skills:    "skills { name description content source }",
	},
	{
		Platform:  "Junie",
		Resource:  "junie",
		ConfigDir: ".junie",
		Skills:    "skills { name description content source }",
	},
	{
		Platform:  "Augment",
		Resource:  "augment",
		ConfigDir: ".augment",
		Skills:    "skills { name description content source }",
	},
	{
		Platform:  "Warp",
		Resource:  "warp",
		ConfigDir: ".warp",
		Skills:    "skills { name description content source }",
	},
	{
		Platform:  "Kilo Code",
		Resource:  "kilocode",
		ConfigDir: ".kilocode",
		Skills:    "skills { name description content source }",
	},
	{
		Platform:  "OpenHands",
		Resource:  "openhands",
		ConfigDir: ".openhands",
		Skills:    "skills { name description content source }",
	},
	{
		Platform:  "Qwen Code",
		Resource:  "qwen.code",
		ConfigDir: ".qwen",
		Skills:    "skills { name description content source }",
	},
}

// buildQuery constructs an MQL query like:
// claude.code(configPath: "/Users/chris/.claude").skills { name content }
func buildQuery(resource, configPath, field string) string {
	return fmt.Sprintf(`%s(configPath: %q).%s`, resource, configPath, field)
}

func runScan(jsonOutput, noColor, verbose, offline bool, project string) error {
	if !jsonOutput {
		fmt.Println(colorLogo(noColor))
		fmt.Println()
	}

	eng, err := engine.New()
	if err != nil {
		return fmt.Errorf("failed to initialize engine: %w", err)
	}
	defer eng.Close()

	client := mondoo.NewClient()
	client.Offline = offline
	result := &reporter.ScanResult{}

	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("failed to determine home directory: %w", err)
	}

	specs := newSpecChecker(eng)

	// Progress goes to stderr, and only to a terminal, so stdout stays the report.
	spin := ui.NewSpinner(os.Stderr, !jsonOutput)
	spin.Start("Scanning")
	for _, ag := range agents {
		spin.Update("Scanning " + ag.Platform)
		configPath := filepath.Join(home, ag.ConfigDir)
		agentResult := &reporter.AgentResult{Platform: ag.Platform, ConfigPath: configPath}

		if ag.Skills != "" {
			query := buildQuery(ag.Resource, configPath, ag.Skills)
			if skills := queryResourceList(eng, query); skills != nil {
				for _, s := range skills {
					skill := extractMap(s)
					if skill == nil {
						continue
					}
					sr := checkSkill(client, specs, getString(skill, "name"), getString(skill, "content"), getString(skill, "source"), "")
					agentResult.Skills = append(agentResult.Skills, sr)
				}

			}
		}

		if ag.Plugins != "" {
			query := buildQuery(ag.Resource, configPath, ag.Plugins)
			if plugins := queryResourceList(eng, query); plugins != nil {
				for _, p := range plugins {
					plugin := extractMap(p)
					if plugin == nil {
						continue
					}
					agentResult.Plugins = append(agentResult.Plugins, reporter.PluginResult{
						Name:    getString(plugin, "name"),
						Version: getString(plugin, "version"),
						Enabled: getBool(plugin, "enabled"),
					})
				}

			}
		}

		if ag.MCPServers != "" {
			query := buildQuery(ag.Resource, configPath, ag.MCPServers)
			if servers := queryResourceList(eng, query); servers != nil {
				for _, s := range servers {
					server := extractMap(s)
					if server == nil {
						continue
					}
					agentResult.MCPServers = append(agentResult.MCPServers, reporter.MCPServerResult{
						Name:    getString(server, "name"),
						Command: getString(server, "command"),
						URL:     getString(server, "url"),
					})
				}

			}
		}

		if ag.Rules != "" {
			query := buildQuery(ag.Resource, configPath, ag.Rules)
			if rules := queryResourceList(eng, query); rules != nil {
				for _, r := range rules {
					rule := extractMap(r)
					if rule == nil {
						continue
					}
					content := getString(rule, "content")
					hash := ""
					if content != "" {
						hash = hasher.Content(content)
					}
					agentResult.Rules = append(agentResult.Rules, reporter.RuleResult{
						Name:   getString(rule, "name"),
						Source: getString(rule, "source"),
						Hash:   hash,
					})
				}

			}
		}

		// Only include agents that have actual data
		if len(agentResult.Skills) > 0 || len(agentResult.Plugins) > 0 ||
			len(agentResult.MCPServers) > 0 || len(agentResult.Rules) > 0 {
			result.Agents = append(result.Agents, *agentResult)
		}
	}

	if project != "" {
		spin.Update("Scanning project " + project)
		pr, err := scanProject(eng, client, specs, project)
		if err != nil {
			spin.Stop()
			return err
		}
		if len(pr.Skills) > 0 || len(pr.Rules) > 0 {
			result.Agents = append(result.Agents, *pr)
		}
	}
	spin.Stop()

	var rep reporter.Reporter
	if jsonOutput {
		rep = &reporter.JSONReporter{Writer: os.Stdout}
	} else {
		rep = &reporter.CLIReporter{
			Writer:  os.Stdout,
			NoColor: noColor,
			Verbose: verbose,
		}
	}

	if err := rep.Report(result); err != nil {
		return fmt.Errorf("failed to write report: %w", err)
	}

	if result.HasCriticalOrHigh() {
		os.Exit(1)
	}
	return nil
}

// checkSkill hashes a skill, looks the hash up in the risk database, and runs
// the specification checks. archive is the .skill package the skill was read
// from, if any. Like the rest of the scan it fails open: a skill the database
// does not know stays "unknown", which never fails the scan. With an offline
// client the lookup is skipped and the skill is "skipped", never "unknown".
func checkSkill(client *mondoo.Client, specs *specChecker, name, content, source, archive string) reporter.SkillResult {
	hash := ""
	if content != "" {
		hash = hasher.Content(content)
	}
	sr := reporter.SkillResult{
		Name:   name,
		Hash:   hash,
		Source: source,
		Status: "unknown",
		URL:    client.SkillURL(name),
	}
	if archive != "" {
		sr.Spec = specs.findingsFor(archive)
	} else {
		sr.Spec = specs.findings(source)
	}
	if hash != "" {
		if client.Offline {
			// "unknown" renders as clean, so say the lookup did not run.
			sr.Status = "skipped"
		} else if resp, _ := client.SearchByHash(hash); resp != nil && len(resp.Reports) > 0 {
			report := resp.Reports[0]
			sr.Status = report.Status
			sr.RiskScore = report.RiskScore
			sr.TopSeverity = report.TopSeverity
			sr.Summary = report.Summary
			sr.PURL = report.PURL
			if u := client.ReportURL(&report); u != "" {
				sr.URL = u
			}
		}
	}
	return sr
}

// scanProject scans a project directory: every skill in it, including those in
// .skill packages, and the agent instruction files (AGENTS.md, CLAUDE.md,
// .cursor/rules, ...) that agents load when they work in it.
func scanProject(eng *engine.Engine, client *mondoo.Client, specs *specChecker, dir string) (*reporter.AgentResult, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve project path: %w", err)
	}
	if fi, err := os.Stat(abs); err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("project %s is not a directory", dir)
	}
	pr := &reporter.AgentResult{Platform: "Project", ConfigPath: abs}

	for _, s := range queryResourceList(eng, fmt.Sprintf(`agentskills(path: %q).skills { name content path archive }`, abs)) {
		skill := extractMap(s)
		if skill == nil {
			continue
		}
		pr.Skills = append(pr.Skills, checkSkill(client, specs,
			getString(skill, "name"), getString(skill, "content"), getString(skill, "path"), getString(skill, "archive")))
	}

	for _, f := range queryResourceList(eng, fmt.Sprintf(`agentinstructions(path: %q).files { path agent content }`, abs)) {
		file := extractMap(f)
		if file == nil {
			continue
		}
		path := getString(file, "path")
		name := path
		if rel, err := filepath.Rel(abs, path); err == nil {
			name = rel
		}
		hash := ""
		if content := getString(file, "content"); content != "" {
			hash = hasher.Content(content)
		}
		pr.Rules = append(pr.Rules, reporter.RuleResult{
			Name: name, Source: path, Hash: hash, Agent: getString(file, "agent"),
		})
	}
	return pr, nil
}

// specChecker runs the embedded Agent Skills specification policy against
// installed skills. Agents can share a skills directory (cline and warp read
// ~/.agents/skills), so results are cached per skill directory.
type specChecker struct {
	eng   validate.Execer
	cache map[string][]reporter.SpecFinding
}

func newSpecChecker(eng validate.Execer) *specChecker {
	return &specChecker{eng: eng, cache: map[string][]reporter.SpecFinding{}}
}

// findings returns the specification checks the skill whose SKILL.md is at
// source fails. Like the rest of the scan it fails open: a source that is not
// a SKILL.md, or a policy that cannot run, yields no findings.
func (c *specChecker) findings(source string) []reporter.SpecFinding {
	if filepath.Base(source) != "SKILL.md" {
		return nil
	}
	return c.findingsFor(filepath.Dir(source))
}

// findingsFor returns the specification checks the skills at path fail: a
// skill directory, or a .skill package.
func (c *specChecker) findingsFor(path string) []reporter.SpecFinding {
	if f, ok := c.cache[path]; ok {
		return f
	}
	var out []reporter.SpecFinding
	if res, err := validate.Run(c.eng, path, validate.SpecPolicy); err == nil {
		for _, chk := range res.Checks {
			if chk.Pass {
				continue
			}
			out = append(out, reporter.SpecFinding{
				UID: chk.UID, Title: chk.Title, Severity: chk.Severity, Warning: chk.Warning,
			})
		}
	}
	c.cache[path] = out
	return out
}

// queryResourceList executes an MQL query that returns a list of resources
// (e.g., "claude.code.skills") and returns the raw list.
func queryResourceList(eng *engine.Engine, query string) []interface{} {
	rawData, err := eng.ExecSingle(query)
	if err != nil || rawData == nil || rawData.Value == nil {
		return nil
	}
	list, ok := rawData.Value.([]interface{})
	if !ok {
		return nil
	}
	return list
}

// Helper functions for extracting typed values from maps

func extractMap(v interface{}) map[string]interface{} {
	m, ok := v.(map[string]interface{})
	if !ok {
		return nil
	}
	return m
}

func getString(m map[string]interface{}, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}

func getBool(m map[string]interface{}, key string) bool {
	v, ok := m[key]
	if !ok || v == nil {
		return false
	}
	b, ok := v.(bool)
	if !ok {
		return false
	}
	return b
}
