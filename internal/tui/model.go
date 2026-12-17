package tui

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"ezhilan/internal/agent"
	"ezhilan/internal/checkpoint"
	"ezhilan/internal/config"
	"ezhilan/internal/memory"
	"ezhilan/internal/mcp"
	"ezhilan/internal/permission"
	"ezhilan/internal/planning"
	"ezhilan/internal/providers"
	"ezhilan/internal/repository"
	"ezhilan/internal/session"
	"ezhilan/internal/shell"
	"ezhilan/internal/tui/filetree"
	"ezhilan/internal/tools"
	"ezhilan/internal/verification"
	"path/filepath"

	"ezhilan/internal/benchmark"
	"ezhilan/internal/browser"
	"ezhilan/internal/evolution"
	"ezhilan/internal/failureanalysis"
	"ezhilan/internal/plugin"
	"ezhilan/internal/knowledgegraph"
	"ezhilan/internal/performance"
	"ezhilan/internal/context"
	"ezhilan/internal/debugging"
	"ezhilan/internal/failover"
	"ezhilan/internal/negotiation"
	"ezhilan/internal/parallel"
	"ezhilan/internal/ratelimit"
	"ezhilan/internal/reliability"
	"ezhilan/internal/research"
	"ezhilan/internal/security"
	"ezhilan/internal/skill"

	"ezhilan/internal/team/allocator"
	"ezhilan/internal/team/blueprint"
	"ezhilan/internal/team/client"
	"ezhilan/internal/team/contract"
	"ezhilan/internal/team/coordinator"
	"ezhilan/internal/team/integration"
	"ezhilan/internal/team/messaging"
	"ezhilan/internal/team/workspace"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var (
	styleUser      = lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true)   // green
	styleAssistant = lipgloss.NewStyle().Foreground(lipgloss.Color("12")).Bold(true)  // blue
	styleSystem    = lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Italic(true) // gray
	styleError     = lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Bold(true)   // red
	styleMuted     = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	styleBorder    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("240"))
)

// maxToolIters caps how many provider<->tool round-trips happen per user message,
// preventing runaway loops.
const maxToolIters = 10

// chatMessage represents one rendered message in the transcript.
type chatMessage struct {
	role    string
	content string
}

// toolMsg carries the result of executing one tool call.
type toolMsg struct {
	id    string
	name  string
	result string
	err   error
}

// model is the bubbletea model for the Ezhilan TUI.
type model struct {
	provider     providers.Provider
	tools        *tools.Registry
	mcp          *mcp.Manager
	agents       *agent.Manager
	shellMgr     *shell.Manager
	fileTree     *filetree.Tree
	ckpt         *checkpoint.Manager
	cfg          *config.Config
	costTracker  *config.CostTracker
	approvalGate *config.ApprovalGate
	memStore     *memory.ProjectMemory
	permMgr      *permission.PermissionManager
	planner      *planning.Planner
	currentPlan  *planning.Plan
	repo         *repository.Repository
	verifyEngine *verification.VerificationEngine
	debugger     *debugging.DebugEngine
	security     *security.SecurityGuardian
	negotiator   *negotiation.NegotiationEngine
	parallelExec *parallel.ParallelEngine
	contextMgr   *context.ContextManager
	reliability  *reliability.ReliabilityManager
	failoverMgr  *failover.FailoverManager
	rateLimiter  *ratelimit.ProviderRateLimiter
	researcher   *research.ResearchEngine
	skillFactory *skill.SkillFactory
	benchmarkLab *benchmark.BenchmarkLab
	browserInst  *browser.Browser
	faEngine     *failureanalysis.Engine
	evolution    *evolution.Engine
	pluginMgr    *plugin.Manager
	teamWorkspace *workspace.Manager
	teamBlueprint *blueprint.Manager
	teamAllocator *allocator.Allocator
	teamContract  *contract.Manager
	teamMessaging *messaging.Manager
	teamIntegration *integration.Manager
	teamCoordinator *coordinator.Coordinator
	teamClient      *client.Client
	teamConnected   bool
	kg              *knowledgegraph.Graph
	perfEngine   *performance.Engine
	sess         *session.Session
	ezhDir       string
	messages     []chatMessage
	input        textinput.Model
	width        int
	height       int
	quitting     bool
	err          error
	loading      bool
	providerName string
	toolIter     int // current provider<->tool round-trip count
	focusTree    bool // which panel has focus: true = file tree, false = chat
	planningMode bool // true when in planning mode
	pendingCall   *providers.ToolCall // stored when a tool call awaits /approve
	}

// initialModel creates a new TUI model.
// If sessionID is non-empty, it resumes that existing session.
func initialModel(p providers.Provider, sessionID string) model {
	ti := textinput.New()
	ti.Placeholder = "Type a message... (Ctrl+D to quit)"
	ti.Focus()
	ti.CharLimit = 10000
	ti.Width = 80

	ezhDir, _ := os.Getwd()
	sess := session.NewRandom(ezhDir)
	ckpt := checkpoint.NewManager(ezhDir)

	messages := []chatMessage{}

	// Resume existing session if sessionID is provided
	if sessionID != "" {
		if resumed, err := session.Load(sessionID, ezhDir); err == nil {
			sess = resumed
			// Replay transcript into messages for display
			for _, turn := range sess.Transcript {
				if turn.Prompt != "" {
					messages = append(messages, chatMessage{role: "user", content: turn.Prompt})
				}
				if turn.Response != "" {
					messages = append(messages, chatMessage{role: "assistant", content: turn.Response})
				}
			}
			fmt.Fprintf(os.Stderr, "resumed session %s (%d turns)\n", sessionID, len(sess.Transcript))
		} else {
			fmt.Fprintf(os.Stderr, "resume: failed to load session %s: %v\n", sessionID, err)
		}
	}
	mcpMgr, err := mcp.NewManager(ezhDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mcp: failed to start servers: %v\n", err)
	}
	shellMgr := shell.NewManager()
	fileTree, err := filetree.NewTree(ezhDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "filetree: failed to build: %v\n", err)
		fileTree = &filetree.Tree{}
	}

	// Initialize new managers
	memStore := memory.NewProjectMemory(ezhDir)
	if err := memStore.Load(); err != nil {
		fmt.Fprintf(os.Stderr, "memory: failed to load: %v\n", err)
	}
	permMgr := permission.NewPermissionManager()
	planner := planning.NewPlanner()
	repo := repository.NewRepository(ezhDir)
	if err := repo.Index(); err != nil {
		fmt.Fprintf(os.Stderr, "repository: failed to index: %v\n", err)
	}
	verifyEngine := verification.NewVerificationEngine(ezhDir)
	debugger := debugging.NewDebugEngine(ezhDir)
	securityGuardian := security.NewSecurityGuardian(ezhDir)
	negotiator := negotiation.NewNegotiationEngine()
	parallelExec := parallel.NewParallelEngine(4)

	// Load config
	cfg, err := config.Load(ezhDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "config: failed to load: %v\n", err)
		cfg = config.DefaultConfig()
	}
	costTracker := config.NewCostTracker(cfg.CostBudget)
	approvalGate := config.NewApprovalGate(cfg.Approval)

	contextMgr := context.NewContextManager(cfg.ContextBudget, int(float64(cfg.ContextBudget)*0.8), cfg.ContextBudget/100)

	// Initialize self-healing components
	reliabilityMgr := reliability.NewReliabilityManager()
	failoverMgr := failover.NewFailoverManager()
	rateLimiter := ratelimit.NewProviderRateLimiter()

	// Register default providers for failover
	failoverMgr.AddProvider("openai", 1)
	failoverMgr.AddProvider("anthropic", 2)

	// Register rate limits for providers (requests per second)
	rateLimiter.AddProvider("openai", 5.0, 10)
	rateLimiter.AddProvider("anthropic", 5.0, 10)

	// Initialize research engine
	researcher := research.NewResearchEngine(ezhDir)
	skillFactory := skill.NewSkillFactory(ezhDir)
	benchmarkLab := benchmark.NewBenchmarkLab(ezhDir)
	benchmarkLab.RegisterDefaultBenchmarks()

	browserInst, err := browser.NewBrowser()
	if err != nil {
		browserInst = nil // browser unavailable (no Chrome)
	}

	kg := knowledgegraph.NewGraph(filepath.Join(ezhDir, ".ezhilan", "kg"))
	if err := kg.Load(); err != nil {
		// Ignore load errors — fresh graph
	}

	perfEngine := performance.NewEngine(filepath.Join(ezhDir, ".ezhilan", "perf"))
	if err := perfEngine.Load(); err != nil {
		// Ignore load errors — fresh engine
	}

	faEngine := failureanalysis.NewEngine(filepath.Join(ezhDir, ".ezhilan", "fa"))
	if err := faEngine.Load(); err != nil {
		// Ignore load errors — fresh engine
	}
	faEngine.RegisterDefaultPatterns()

	evolutionEngine := evolution.NewEngine(filepath.Join(ezhDir, ".ezhilan", "evolution"))
	if err := evolutionEngine.Load(); err != nil {
		// Ignore load errors — fresh engine
	}

	pluginMgr := plugin.NewManager(filepath.Join(ezhDir, ".ezhilan", "plugins"), plugin.HostAPI{})
	if err := plugin.EnsureDir(filepath.Join(ezhDir, ".ezhilan", "plugins")); err != nil {
		// Ignore dir creation errors
	}
	if _, err := pluginMgr.Discover(); err != nil {
		// Ignore discovery errors
	}

	teamWorkspace := workspace.NewManager(filepath.Join(ezhDir, ".ezhilan", "team", "workspace"))
	if err := teamWorkspace.Load(); err != nil {
		// Ignore load errors — fresh workspace
	}

	teamBlueprint := blueprint.NewManager(filepath.Join(ezhDir, ".ezhilan", "team", "blueprint"))
	if err := teamBlueprint.Load(); err != nil {
		// Ignore load errors — fresh blueprint
	}

	teamAllocator := allocator.NewAllocator()

	teamContract := contract.NewManager(filepath.Join(ezhDir, ".ezhilan", "team", "contract"))
	if err := teamContract.Load(); err != nil {
		// Ignore load errors — fresh contracts
	}

	teamMessaging := messaging.NewManager(filepath.Join(ezhDir, ".ezhilan", "team", "messaging"))
	if err := teamMessaging.Load(); err != nil {
		// Ignore load errors — fresh messages
	}

	teamIntegration := integration.NewManager(filepath.Join(ezhDir, ".ezhilan", "team", "integration"))
	if err := teamIntegration.Load(); err != nil {
		// Ignore load errors — fresh integration
	}

	teamCoordinator := coordinator.NewCoordinator(filepath.Join(ezhDir, ".ezhilan", "team", "coordinator"))
	if err := teamCoordinator.Load(); err != nil {
		// Ignore load errors — fresh coordinator
	}

	// Initialize team sync client if configured via environment variables.
	var teamClient *client.Client
	teamConnected := false
	teamServerURL := os.Getenv("EZHILAN_TEAM_SERVER")
	teamProjectID := os.Getenv("EZHILAN_TEAM_PROJECT")
	teamMemberID := os.Getenv("EZHILAN_TEAM_MEMBER_ID")
	teamMemberName := os.Getenv("EZHILAN_TEAM_MEMBER_NAME")
	if teamServerURL != "" && teamProjectID != "" && teamMemberID != "" {
		if teamMemberName == "" {
			teamMemberName = teamMemberID
		}
		tc := client.New(client.Config{
			ServerURL:   teamServerURL,
			ProjectID:   teamProjectID,
			MemberID:    teamMemberID,
			MemberName:  teamMemberName,
			HeartbeatInterval: 5 * time.Second,
		})
		// Set up event handlers for TUI display.
		tc.OnPresenceUpdate = func(presences []client.Presence) {
			// Presence updates are displayed in the team panel header.
			_ = presences
		}
		tc.OnFileIntent = func(fi client.FileIntent) {
			fmt.Fprintf(os.Stderr, "team: %s is editing %s (%s)\n", fi.MemberID, fi.FilePath, fi.Intent)
		}
		tc.OnDecisionCreated = func(d client.Decision) {
			fmt.Fprintf(os.Stderr, "team: new decision: %s\n", d.Content)
		}
		tc.OnTaskClaimed = func(taskID, memberID string) {
			fmt.Fprintf(os.Stderr, "team: task %s claimed by %s\n", taskID, memberID)
		}
		if err := tc.Connect(teamServerURL, 0); err != nil {
			fmt.Fprintf(os.Stderr, "team: failed to connect to %s: %v\n", teamServerURL, err)
		} else {
			teamClient = tc
			teamConnected = true
			fmt.Fprintf(os.Stderr, "team: connected to %s (project=%s, member=%s)\n", teamServerURL, teamProjectID, teamMemberID)
		}
	}

	return model{
		provider:     p,
		tools:        tools.NewRegistry(shellMgr),
		mcp:          mcpMgr,
		agents:       agent.NewManager(),
		shellMgr:     shellMgr,
		fileTree:     fileTree,
		ckpt:         ckpt,
		memStore:     memStore,
		permMgr:      permMgr,
		planner:      planner,
		repo:         repo,
		verifyEngine: verifyEngine,
		debugger:     debugger,
		security:     securityGuardian,
		negotiator:   negotiator,
		parallelExec: parallelExec,
		contextMgr:   contextMgr,
		reliability:  reliabilityMgr,
		failoverMgr:  failoverMgr,
		rateLimiter:  rateLimiter,
		researcher:   researcher,
		skillFactory: skillFactory,
		benchmarkLab: benchmarkLab,
		browserInst:  browserInst,
		faEngine:     faEngine,
		evolution:    evolutionEngine,
		pluginMgr:    pluginMgr,
		teamWorkspace: teamWorkspace,
		teamBlueprint: teamBlueprint,
		teamAllocator: teamAllocator,
		teamContract:  teamContract,
		teamMessaging: teamMessaging,
		teamIntegration: teamIntegration,
		teamCoordinator: teamCoordinator,
		teamClient:      teamClient,
		teamConnected:   teamConnected,
		kg:           kg,
		perfEngine:   perfEngine,
		cfg:          cfg,
		costTracker:  costTracker,
		approvalGate: approvalGate,
		sess:         sess,
		ezhDir:       ezhDir,
		messages:     messages,
		input:        ti,
		providerName: p.Name(),
	}
}

// Init returns the initial command.
func (m model) Init() tea.Cmd {
	return m.input.Focus()
}

// Update handles messages.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.KeyMsg:
		// File tree navigation when tree has focus
		if m.focusTree {
			switch msg.Type {
			case tea.KeyTab:
				m.focusTree = false
				m.input.Focus()
				return m, nil
			case tea.KeyUp:
				m.fileTree.MoveCursor(-1)
				return m, nil
			case tea.KeyDown:
				m.fileTree.MoveCursor(1)
				return m, nil
			case tea.KeyLeft:
				node := m.fileTree.Cursor()
				if node != nil && node.IsDir && node.Expanded {
					node.Expanded = false
					m.fileTree.Refresh()
				} else if node != nil && node.Level > 0 {
					// Move up to parent level - just move cursor up past children
					m.fileTree.MoveCursor(-1)
				}
				return m, nil
			case tea.KeyRight:
				node := m.fileTree.Cursor()
				if node != nil && node.IsDir && !node.Expanded {
					node.Expanded = true
					m.fileTree.Refresh()
				}
				return m, nil
			case tea.KeyEnter:
				node := m.fileTree.Cursor()
				if node != nil && node.IsDir {
					node.Expanded = !node.Expanded
					m.fileTree.Refresh()
				}
				return m, nil
			}
		}

		switch msg.Type {
		case tea.KeyTab:
			m.focusTree = true
			return m, nil
		case tea.KeyCtrlC, tea.KeyCtrlD:
			m.quitting = true
			if m.mcp != nil {
				_ = m.mcp.Close()
			}
			if m.shellMgr != nil {
				_ = m.shellMgr.Close()
			}
			return m, tea.Quit
		case tea.KeyEnter:
			text := strings.TrimSpace(m.input.Value())
			if text == "" {
				return m, nil
			}
			m.input.SetValue("")

			// Subagent commands
			if strings.HasPrefix(text, "/subagent ") {
				name := strings.TrimSpace(strings.TrimPrefix(text, "/subagent"))
				if name == "" {
					m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /subagent <name>"})
					return m, nil
				}
				sub, err := m.agents.Spawn(agent.Config{Name: name, ParentID: m.sess.ID})
				if err != nil {
					m.err = err
					return m, nil
				}
				m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("spawned subagent %s (%s) with %d token budget", sub.ID, sub.Name, sub.MaxTokens)})
				return m, nil
			}
			if text == "/agents" {
				ag := m.agents.List()
				if len(ag) == 0 {
					m.messages = append(m.messages, chatMessage{role: "system", content: "no subagents"})
					return m, nil
				}
				var lines []string
				for _, a := range ag {
					lines = append(lines, a.Summary())
				}
				m.messages = append(m.messages, chatMessage{role: "system", content: "subagents:\n" + strings.Join(lines, "\n")})
				return m, nil
			}
			if strings.HasPrefix(text, "/subkill ") {
				id := strings.TrimSpace(strings.TrimPrefix(text, "/subkill"))
				if err := m.agents.Terminate(id); err != nil {
					m.err = err
					return m, nil
				}
				m.messages = append(m.messages, chatMessage{role: "system", content: "terminated subagent " + id})
				return m, nil
			}
			if strings.HasPrefix(text, "/subcontext ") {
				id := strings.TrimSpace(strings.TrimPrefix(text, "/subcontext"))
				snap, err := m.agents.ContextSnapshot(id)
				if err != nil {
					m.err = err
					return m, nil
				}
				if len(snap) == 0 {
					m.messages = append(m.messages, chatMessage{role: "system", content: "subagent " + id + " has empty context"})
					return m, nil
				}
				var lines []string
				for _, msg := range snap {
					preview := msg.Content
					if len(preview) > 120 {
						preview = preview[:120] + "..."
					}
					lines = append(lines, fmt.Sprintf("  [%s] %s: %s", msg.Time.Format("15:04:05"), msg.Role, preview))
				}
				m.messages = append(m.messages, chatMessage{role: "system", content: "context for " + id + ":\n" + strings.Join(lines, "\n")})
				return m, nil
			}

			// /undo: restore the most recent checkpoint
			if text == "/undo" {
				cps, err := m.ckpt.List()
				if err != nil {
					m.err = err
					return m, nil
				}
				if len(cps) == 0 {
					m.messages = append(m.messages, chatMessage{role: "system", content: "no checkpoints to restore"})
					return m, nil
				}
				latest := cps[0]
				restored, err := m.ckpt.Restore(latest.ID)
				if err != nil {
					m.err = err
					return m, nil
				}
				if err := m.ckpt.Delete(latest.ID); err != nil {
					m.err = err
					return m, nil
				}
				var files []string
				for f := range restored {
					files = append(files, f)
				}
				m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("undid %s: restored %d file(s): %s", latest.Message, len(restored), strings.Join(files, ", "))})
				return m, nil
				}

				// /approve: approve a pending tool call and execute it.
				if text == "/approve" {
					if m.pendingCall != nil {
						call := *m.pendingCall
						m.pendingCall = nil
						m.messages = append(m.messages, chatMessage{role: "system", content: "approval granted — executing " + call.Name})
						return m, m.toolExecCmd(call)
					}
					m.messages = append(m.messages, chatMessage{role: "system", content: "no pending approval"})
						return m, nil
					}

				// /retry: test retry with backoff
				if text == "/retry" {
					attempts := 0
					result := m.reliability.ExecuteWithRetry(func() error {
						attempts++
						if attempts < 3 {
							return errors.New("transient failure (attempt " + fmt.Sprintf("%d", attempts) + ")")
						}
						return nil
					})
					if result.Success {
						m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("/retry: succeeded after %d attempt(s) in %v", result.Attempts, result.TotalTime)})
					} else {
						m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("/retry: failed after %d attempt(s): %v", result.Attempts, result.LastError)})
					}
					return m, nil
				}

				// /circuit: show circuit breaker state
				if text == "/circuit" {
					m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("/circuit: state=%s failures=%d", string(m.reliability.State()), m.reliability.Failures())})
					return m, nil
				}

				// /failover: show provider failover status
				if text == "/failover" {
					providers := m.failoverMgr.GetAllProviders()
					if len(providers) == 0 {
						m.messages = append(m.messages, chatMessage{role: "system", content: "/failover: no providers configured"})
						return m, nil
					}
					var lines []string
					lines = append(lines, "/failover: provider status")
					for _, p := range providers {
						lines = append(lines, fmt.Sprintf("  %s (priority %d): %s, fails=%d, successes=%d", p.Name, p.Priority, string(p.Status), p.FailCount, p.SuccessCount))
					}
					m.messages = append(m.messages, chatMessage{role: "system", content: strings.Join(lines, "\n")})
					return m, nil
				}

				// /ratelimit: show rate limit token status
				if text == "/ratelimit" {
					var lines []string
					lines = append(lines, "/ratelimit: token bucket status")
					for _, p := range m.failoverMgr.GetAllProviders() {
						tokens := m.rateLimiter.GetTokens(p.Name)
						lines = append(lines, fmt.Sprintf("  %s: %.2f tokens available", p.Name, tokens))
					}
					m.messages = append(m.messages, chatMessage{role: "system", content: strings.Join(lines, "\n")})
						return m, nil
					}

					// /skill-list: list all skills
					if text == "/skill-list" {
						skills := m.skillFactory.GetAll()
						if len(skills) == 0 {
							m.messages = append(m.messages, chatMessage{role: "system", content: "/skill-list: no skills found"})
							return m, nil
						}
						var lines []string
						lines = append(lines, "/skill-list: skills")
						for _, s := range skills {
							lines = append(lines, fmt.Sprintf("  %s [%s] %s — %s, %d uses, %d%% success", s.ID[:8], string(s.Status), s.Name, string(s.Type), s.UsageCount, s.SuccessRate()))
						}
						m.messages = append(m.messages, chatMessage{role: "system", content: strings.Join(lines, "\n")})
						return m, nil
					}

					// /skill-create <name>: create a new draft skill
					if strings.HasPrefix(text, "/skill-create ") {
						name := strings.TrimSpace(strings.TrimPrefix(text, "/skill-create "))
						if name == "" {
							m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /skill-create <name>"})
							return m, nil
						}
						s, err := m.skillFactory.Create(name, "Skill created via TUI", string(skill.SkillTypeWorkflow), nil, "tui")
						if err != nil {
							m.err = err
							return m, nil
						}
						m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("created skill %s (%s) as draft", s.ID[:8], s.Name)})
						return m, nil
					}

					// /skill-validate <id>: mark a skill as validated
					if strings.HasPrefix(text, "/skill-validate ") {
						id := strings.TrimSpace(strings.TrimPrefix(text, "/skill-validate "))
						if err := m.skillFactory.Validate(id); err != nil {
							m.err = err
							return m, nil
						}
						m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("validated skill %s", id[:8])})
						return m, nil
					}

					// /skill-search <query>: search skills
					if strings.HasPrefix(text, "/skill-search ") {
						query := strings.TrimSpace(strings.TrimPrefix(text, "/skill-search "))
						if query == "" {
							m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /skill-search <query>"})
							return m, nil
						}
						results := m.skillFactory.Search(query)
						if len(results) == 0 {
							m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("/skill-search: no skills matching %q", query)})
							return m, nil
						}
						var lines []string
						lines = append(lines, fmt.Sprintf("/skill-search: %d result(s) for %q", len(results), query))
						for _, s := range results {
							lines = append(lines, fmt.Sprintf("  %s [%s] %s — %s", s.ID[:8], string(s.Status), s.Name, s.Description))
						}
						m.messages = append(m.messages, chatMessage{role: "system", content: strings.Join(lines, "\n")})
						return m, nil
					}

					// /skill-run <id>: execute a validated skill's steps
					if strings.HasPrefix(text, "/skill-run ") {
						id := strings.TrimSpace(strings.TrimPrefix(text, "/skill-run "))
						s, err := m.skillFactory.Get(id)
						if err != nil {
							m.err = err
							return m, nil
						}
						if s.Status != skill.SkillStatusValidated {
							m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("skill %s is %s (must be validated to run)", id[:8], string(s.Status))})
							return m, nil
						}
						if len(s.Steps) == 0 {
							m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("skill %s has no steps to run", id[:8])})
							return m, nil
						}
						start := time.Now()
						success := true
						for _, step := range s.Steps {
							result, err := m.tools.Execute(step.Action, step.Params)
							if err != nil {
								m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("step %d (%s) failed: %v", step.Order, step.Action, err)})
								success = false
								break
							}
							m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("step %d (%s): %s", step.Order, step.Action, result)})
						}
						duration := time.Since(start).Seconds()
						if err := m.skillFactory.RecordUsage(id, success, duration); err != nil {
							m.err = err
							return m, nil
						}
						if success {
							m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("/skill-run: completed %d step(s) in %.2fs", len(s.Steps), duration)})
						} else {
							m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("/skill-run: failed after %.2fs", duration)})
						}
						return m, nil
					}

					// /plan: create a plan for an objective
				if strings.HasPrefix(text, "/plan ") {
					objective := strings.TrimSpace(strings.TrimPrefix(text, "/plan "))
					if objective == "" {
						m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /plan <objective>"})
						return m, nil
					}
					plan, err := m.planner.DecomposeObjective(objective)
					if err != nil {
						m.err = err
						return m, nil
					}
					m.currentPlan = plan
					m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("created plan %s with %d tasks for: %s", plan.ID, len(plan.Tasks), objective)})
					return m, nil
				}

				// /tasks: list tasks in current plan
				if text == "/tasks" {
					if m.currentPlan == nil {
						m.messages = append(m.messages, chatMessage{role: "system", content: "no active plan. use /plan <objective> to create one"})
						return m, nil
					}
					var lines []string
					for _, taskID := range m.currentPlan.TaskOrder {
						task := m.currentPlan.Tasks[taskID]
						statusIcon := "○"
						switch task.Status {
						case planning.TaskStatusCompleted:
							statusIcon = "✓"
						case planning.TaskStatusInProgress:
							statusIcon = "◐"
						case planning.TaskStatusFailed:
							statusIcon = "✗"
						case planning.TaskStatusBlocked:
							statusIcon = "⊗"
						}
						lines = append(lines, fmt.Sprintf("  %s [%s] %s (priority: %d)", statusIcon, task.Status, task.Name, task.Priority))
					}
					completion := m.currentPlan.GetTaskCompletion()
					lines = append(lines, fmt.Sprintf("\ncompletion: %.0f%%", completion))
					m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("plan %s — %d tasks:\n%s", m.currentPlan.ID, len(m.currentPlan.Tasks), strings.Join(lines, "\n"))})
					return m, nil
				}

				// /revise: revise a failed task
				if strings.HasPrefix(text, "/revise ") {
					parts := strings.SplitN(strings.TrimPrefix(text, "/revise "), " ", 2)
					if len(parts) < 2 {
						m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /revise <task_id> <reason>"})
						return m, nil
					}
					taskID := parts[0]
					reason := parts[1]
					if err := m.planner.RevisePlan(m.currentPlan, taskID, reason); err != nil {
						m.err = err
						return m, nil
					}
					m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("revised task %s: %s", taskID, reason)})
					return m, nil
				}

				// /repo-index: re-index repository
				if text == "/repo-index" {
					if err := m.repo.Index(); err != nil {
						m.err = err
						return m, nil
					}
					stats := m.repo.GetFileStats()
					var lines []string
					for lang, count := range stats {
						lines = append(lines, fmt.Sprintf("  %s: %d files", lang, count))
					}
					m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("repository indexed: %d files\n%s", len(m.repo.Files), strings.Join(lines, "\n"))})
					return m, nil
					}

					// --- Team Sync commands ---
					// /team status: show online members and their current tasks
					if text == "/team status" {
						if !m.teamConnected || m.teamClient == nil {
							m.messages = append(m.messages, chatMessage{role: "system", content: "/team status: not connected to team server. Set EZHILAN_TEAM_SERVER, EZHILAN_TEAM_PROJECT, EZHILAN_TEAM_MEMBER_ID"})
							return m, nil
						}
						m.messages = append(m.messages, chatMessage{role: "system", content: "/team status: team client connected (presence via WebSocket updates)"})
						return m, nil
					}

					// /team tasks: list project tasks
					if text == "/team tasks" {
						if !m.teamConnected || m.teamClient == nil {
							m.messages = append(m.messages, chatMessage{role: "system", content: "/team tasks: not connected to team server"})
							return m, nil
						}
						m.messages = append(m.messages, chatMessage{role: "system", content: "/team tasks: use `ezhilan team-tasks --team-project-id <id>` from CLI"})
						return m, nil
					}

					// /team intent <file>: announce editing a file
					if strings.HasPrefix(text, "/team intent ") {
						if !m.teamConnected || m.teamClient == nil {
							m.messages = append(m.messages, chatMessage{role: "system", content: "/team intent: not connected to team server"})
							return m, nil
						}
						filePath := strings.TrimSpace(strings.TrimPrefix(text, "/team intent "))
						if err := m.teamClient.SendFileIntent(filePath, "edit"); err != nil {
							m.err = err
							return m, nil
						}
						m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("/team intent: announced editing %s", filePath)})
						return m, nil
					}

					// /team decision <text>: record a shared decision
					if strings.HasPrefix(text, "/team decision ") {
						if !m.teamConnected || m.teamClient == nil {
							m.messages = append(m.messages, chatMessage{role: "system", content: "/team decision: not connected to team server"})
							return m, nil
						}
						content := strings.TrimSpace(strings.TrimPrefix(text, "/team decision "))
						if err := m.teamClient.SendDecision(content); err != nil {
							m.err = err
							return m, nil
						}
						m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("/team decision: recorded: %s", content)})
						return m, nil
					}

					// /team context: show shared project decisions for agent context
					if text == "/team context" {
						if !m.teamConnected || m.teamClient == nil {
							m.messages = append(m.messages, chatMessage{role: "system", content: "/team context: not connected to team server"})
							return m, nil
						}
						decisions, err := m.teamClient.GetDecisionsContext()
						if err != nil {
							m.err = err
							return m, nil
						}
						var lines []string
						lines = append(lines, "# Shared Project Decisions")
						lines = append(lines, "Load these into agent context before starting work:")
						lines = append(lines, "")
						for _, d := range decisions {
							lines = append(lines, fmt.Sprintf("- [%s] %s (by %s)", d.CreatedAt.Format("2006-01-02 15:04"), d.Content, d.AuthorID))
						}
						m.messages = append(m.messages, chatMessage{role: "system", content: strings.Join(lines, "\n")})
						return m, nil
					}
					if strings.HasPrefix(text, "/repo-search ") {
					query := strings.TrimSpace(strings.TrimPrefix(text, "/repo-search "))
					if query == "" {
						m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /repo-search <query>"})
						return m, nil
					}
					symbols := m.repo.SearchSymbols(query)
					if len(symbols) == 0 {
						m.messages = append(m.messages, chatMessage{role: "system", content: "no symbols found"})
						return m, nil
					}
					var lines []string
					for _, sym := range symbols {
						lines = append(lines, fmt.Sprintf("  %s:%d — %s (%s)", sym.File, sym.Line, sym.Name, sym.Kind))
					}
					m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("found %d symbols:\n%s", len(symbols), strings.Join(lines, "\n"))})
					return m, nil
				}

				// /remember: add to project memory
				if strings.HasPrefix(text, "/remember ") {
					parts := strings.SplitN(strings.TrimPrefix(text, "/remember "), " ", 3)
					if len(parts) < 3 {
						m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /remember <type> <title> <content>"})
						return m, nil
					}
					entryType := memory.MemoryEntryType(parts[0])
					entry := &memory.MemoryEntry{
						Type:      entryType,
						Title:     parts[1],
						Content:   parts[2],
						Source:    "user",
						Tags:      []string{},
					}
					if err := m.memStore.Add(entry); err != nil {
						m.err = err
						return m, nil
					}
					m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("remembered: %s (%s)", entry.Title, entry.Type)})
					return m, nil
				}

				// /memory: search project memory
				if strings.HasPrefix(text, "/memory ") {
					query := strings.TrimSpace(strings.TrimPrefix(text, "/memory "))
					if query == "" {
						m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /memory <query>"})
						return m, nil
					}
					results := m.memStore.Search(query)
					if len(results) == 0 {
						m.messages = append(m.messages, chatMessage{role: "system", content: "no matching memories"})
						return m, nil
					}
					var lines []string
					for _, entry := range results {
						lines = append(lines, fmt.Sprintf("  [%s] %s — %s", entry.Type, entry.Title, entry.Content[:min(80, len(entry.Content))]))
					}
					m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("found %d memories:\n%s", len(results), strings.Join(lines, "\n"))})
					return m, nil
				}

				// /permissions: list permission rules
				if text == "/permissions" {
					rules := m.permMgr.GetRules()
					var lines []string
					for _, rule := range rules {
						lines = append(lines, fmt.Sprintf("  %s — %s → %s (%s)", rule.Type, rule.Pattern, rule.Level, rule.Reason))
					}
					m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("permission rules (%d):\n%s", len(rules), strings.Join(lines, "\n"))})
					return m, nil
				}

				// /verify: run verification (tests)
				if text == "/verify" {
					result, err := m.verifyEngine.RunTests(m.sess.ID)
					if err != nil {
						m.err = err
						return m, nil
					}
					m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("verification: %s — %d passed, %d failed (%d tests)", result.Status, result.Passed, result.Failed, result.Total)})
					return m, nil
				}

				// /test: run tests
				if text == "/test" {
					result, err := m.verifyEngine.RunTests(m.sess.ID)
					if err != nil {
						m.err = err
						return m, nil
					}
					m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("tests: %s — %d passed, %d failed, %d skipped", result.Status, result.Passed, result.Failed, result.Skipped)})
					return m, nil
				}

				// /build: run build
				if text == "/build" {
					result, err := m.verifyEngine.RunBuild(m.sess.ID)
					if err != nil {
						m.err = err
						return m, nil
					}
					m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("build: %s", result.Status)})
					return m, nil
				}

				// /lint: run lint
				if text == "/lint" {
					result, err := m.verifyEngine.RunLint(m.sess.ID)
					if err != nil {
						m.err = err
						return m, nil
					}
					m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("lint: %s", result.Status)})
					return m, nil
				}

				// /debug: analyze last error output
				if strings.HasPrefix(text, "/debug ") {
					errorText := strings.TrimSpace(strings.TrimPrefix(text, "/debug "))
					if errorText == "" {
						m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /debug <error_output>"})
						return m, nil
					}
					errors := m.debugger.AnalyzeError(errorText, m.sess.ID)
					if len(errors) == 0 {
						m.messages = append(m.messages, chatMessage{role: "system", content: "no errors detected in output"})
						return m, nil
					}
					var lines []string
					for _, err := range errors {
						lines = append(lines, fmt.Sprintf("  [%s] %s (line %d) — %s", err.Type, err.Message, err.Line, err.SuggestedFix))
					}
					m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("debug: %d error(s) found:\n%s", len(errors), strings.Join(lines, "\n"))})
					return m, nil
				}

				// /sec-scan: run security scan
				if text == "/sec-scan" {
					findings, err := m.security.Scan()
					if err != nil {
						m.err = err
						return m, nil
					}
					critical := 0
					high := 0
					for _, f := range findings {
						if f.Severity == security.SeverityCritical {
							critical++
						} else if f.Severity == security.SeverityHigh {
							high++
						}
					}
					m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("security scan: %d findings (%d critical, %d high)", len(findings), critical, high)})
					return m, nil
				}

				// /sec-findings: list security findings
				if text == "/sec-findings" {
					findings := m.security.GetFindings()
					if len(findings) == 0 {
						m.messages = append(m.messages, chatMessage{role: "system", content: "no security findings. run /sec-scan first"})
						return m, nil
					}
					var lines []string
					for _, f := range findings {
						lines = append(lines, fmt.Sprintf("  [%s] %s — %s (%s:%d)", f.Severity, f.Title, f.Description, f.File, f.Line))
					}
					m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("security findings (%d):\n%s", len(findings), strings.Join(lines, "\n"))})
						return m, nil
					}

					// /negotiate: create a negotiation session
					if strings.HasPrefix(text, "/negotiate ") {
						topic := strings.TrimSpace(strings.TrimPrefix(text, "/negotiate "))
						if topic == "" {
							m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /negotiate <topic>"})
							return m, nil
						}
						sessionID := fmt.Sprintf("neg-%d", time.Now().UnixNano())
						m.negotiator.CreateSession(sessionID, topic, []string{"agent-1", "agent-2"})
						m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("created negotiation session %s on: %s", sessionID, topic)})
						return m, nil
					}

					// /negotiations: list open negotiation sessions
					if text == "/negotiations" {
						sessions := m.negotiator.GetOpenSessions()
						if len(sessions) == 0 {
							m.messages = append(m.messages, chatMessage{role: "system", content: "no open negotiation sessions"})
							return m, nil
						}
						var lines []string
						for _, s := range sessions {
							lines = append(lines, fmt.Sprintf("  %s — %s (%d messages)", s.ID, s.Topic, len(s.Messages)))
						}
						m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("open negotiations (%d):\n%s", len(sessions), strings.Join(lines, "\n"))})
						return m, nil
					}

					// /negotiate-msg: post a message to a negotiation session
					if strings.HasPrefix(text, "/negotiate-msg ") {
						parts := strings.SplitN(strings.TrimPrefix(text, "/negotiate-msg "), " ", 2)
						if len(parts) < 2 {
							m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /negotiate-msg <session_id> <message>"})
							return m, nil
						}
						sessionID := parts[0]
						content := parts[1]
						msg := negotiation.NegotiationMessage{
							Type:      negotiation.MessageTypeProposal,
							From:      "user",
							To:        "all",
							Topic:     "",
							Content:   content,
							Evidence:  []string{},
						}
						if err := m.negotiator.PostMessage(sessionID, msg); err != nil {
							m.err = err
							return m, nil
						}
						m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("posted to negotiation %s", sessionID)})
						return m, nil
					}

					// /parallel: run commands in parallel
					if strings.HasPrefix(text, "/parallel ") {
						cmdStr := strings.TrimPrefix(text, "/parallel ")
						cmds := strings.Split(cmdStr, " || ")
						if len(cmds) < 2 {
							m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /parallel <cmd1> || <cmd2> || ..."})
							return m, nil
						}
						for i, cmd := range cmds {
							cmd = strings.TrimSpace(cmd)
							parts := strings.Fields(cmd)
							if len(parts) == 0 {
								continue
							}
							task := &parallel.ParallelTask{
								ID:       fmt.Sprintf("task-%d", i),
								Name:     cmd,
								Command:  parts[0],
								Args:     parts[1:],
								Status:   parallel.TaskStatusPending,
							}
							m.parallelExec.AddTask(task)
						}
						result := m.parallelExec.Execute()
						var lines []string
						for _, t := range result.Tasks {
							statusIcon := "○"
							switch t.Status {
							case parallel.TaskStatusCompleted:
								statusIcon = "✓"
							case parallel.TaskStatusFailed:
								statusIcon = "✗"
							case parallel.TaskStatusBlocked:
								statusIcon = "⊗"
							}
							lines = append(lines, fmt.Sprintf("  %s %s — %s", statusIcon, t.Name, t.Status))
						}
						m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("parallel execution: %d completed, %d failed (%.2fs)\n%s", result.Completed, result.Failed, result.Duration, strings.Join(lines, "\n"))})
							return m, nil
						}

						// /research: research a topic via web
						if strings.HasPrefix(text, "/research ") {
							query := strings.TrimSpace(strings.TrimPrefix(text, "/research "))
							if query == "" {
								m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /research <query>"})
								return m, nil
							}
							urls := []string{}
							if strings.Contains(strings.ToLower(query), "react") {
								urls = append(urls, "https://react.dev/")
							}
							if strings.Contains(strings.ToLower(query), "python") {
								urls = append(urls, "https://docs.python.org/3/")
							}
							if strings.Contains(strings.ToLower(query), "go") || strings.Contains(strings.ToLower(query), "golang") {
								urls = append(urls, "https://go.dev/doc/")
							}
							if len(urls) == 0 {
								urls = append(urls, "https://www.google.com/search?q="+strings.ReplaceAll(query, " ", "+"))
							}
							result, err := m.researcher.ResearchWeb(query, urls)
							if err != nil {
								m.err = err
								return m, nil
							}
							var lines []string
							lines = append(lines, result.Summary)
							if len(result.KeyFindings) > 0 {
								lines = append(lines, "\nKey findings:")
								for _, f := range result.KeyFindings {
									lines = append(lines, fmt.Sprintf("  • %s", f))
								}
							}
							m.messages = append(m.messages, chatMessage{role: "system", content: strings.Join(lines, "\n")})
							return m, nil
						}

						// /research-github: research a GitHub repository
						if strings.HasPrefix(text, "/research-github ") {
							repoURL := strings.TrimSpace(strings.TrimPrefix(text, "/research-github "))
							if repoURL == "" {
								m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /research-github <github-repo-url>"})
								return m, nil
							}
							result, err := m.researcher.ResearchGitHub(repoURL)
							if err != nil {
								m.err = err
								return m, nil
							}
							var lines []string
							lines = append(lines, result.Summary)
							if len(result.KeyFindings) > 0 {
								lines = append(lines, "\nKey findings:")
								for _, f := range result.KeyFindings {
									lines = append(lines, fmt.Sprintf("  • %s", f))
								}
							}
							m.messages = append(m.messages, chatMessage{role: "system", content: strings.Join(lines, "\n")})
								return m, nil
							}

							// /skills: list all skills
							if text == "/skills" {
								skills := m.skillFactory.GetAll()
								if len(skills) == 0 {
									m.messages = append(m.messages, chatMessage{role: "system", content: "no skills yet"})
									return m, nil
								}
								var lines []string
								for _, s := range skills {
									statusIcon := "○"
									if s.Status == skill.SkillStatusValidated {
										statusIcon = "✓"
									}
									lines = append(lines, fmt.Sprintf("  %s %s — %s (used %d times)", statusIcon, s.Name, s.Description, s.UsageCount))
								}
								m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("skills (%d):\n%s", len(skills), strings.Join(lines, "\n"))})
								return m, nil
							}

							// /skills-search <query>: search skills
							if strings.HasPrefix(text, "/skills-search ") {
								query := strings.TrimSpace(strings.TrimPrefix(text, "/skills-search "))
								if query == "" {
									m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /skills-search <query>"})
									return m, nil
								}
								results := m.skillFactory.Search(query)
								if len(results) == 0 {
									m.messages = append(m.messages, chatMessage{role: "system", content: "no matching skills"})
									return m, nil
								}
								var lines []string
								for _, s := range results {
									lines = append(lines, fmt.Sprintf("  %s — %s (%s)", s.Name, s.Description, s.Status))
								}
								m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("skills matching '%s':\n%s", query, strings.Join(lines, "\n"))})
								return m, nil
							}

							// /skills-suggest <objective>: suggest skills for an objective
							if strings.HasPrefix(text, "/skills-suggest ") {
								objective := strings.TrimSpace(strings.TrimPrefix(text, "/skills-suggest "))
								if objective == "" {
									m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /skills-suggest <objective>"})
									return m, nil
								}
								suggestions := m.skillFactory.SuggestSkills(objective)
								if len(suggestions) == 0 {
									m.messages = append(m.messages, chatMessage{role: "system", content: "no matching skills"})
									return m, nil
								}
								var lines []string
								for _, s := range suggestions {
									lines = append(lines, fmt.Sprintf("  %s — %s", s.Name, s.Description))
								}
								m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("skills for '%s':\n%s", objective, strings.Join(lines, "\n"))})
								return m, nil
							}

							// /skills-use <id>: record skill usage
							if strings.HasPrefix(text, "/skills-use ") {
								parts := strings.SplitN(strings.TrimPrefix(text, "/skills-use "), " ", 2)
								if len(parts) < 2 {
									m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /skills-use <id> <success|fail>"})
									return m, nil
								}
								id := parts[0]
								successStr := parts[1]
								success := successStr == "success" || successStr == "1" || successStr == "true"
								if err := m.skillFactory.RecordUsage(id, success, 0); err != nil {
									m.err = err
									return m, nil
								}
								m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("recorded skill %s usage: %v", id, success)})
								return m, nil
							}

							// /skills-validate <id>: validate a skill
							if strings.HasPrefix(text, "/skills-validate ") {
								id := strings.TrimSpace(strings.TrimPrefix(text, "/skills-validate "))
								if id == "" {
									m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /skills-validate <id>"})
									return m, nil
								}
								if err := m.skillFactory.Validate(id); err != nil {
									m.err = err
									return m, nil
								}
								m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("validated skill %s", id)})
									return m, nil
								}

								// /benchmarks: list all benchmarks
								if text == "/benchmarks" {
									benchmarks := m.benchmarkLab.GetAllBenchmarks()
									if len(benchmarks) == 0 {
										m.messages = append(m.messages, chatMessage{role: "system", content: "no benchmarks defined"})
										return m, nil
									}
									var lines []string
									for _, b := range benchmarks {
										lines = append(lines, fmt.Sprintf("  %s — %s (%s, %s)", b.ID, b.Name, b.Category, b.Difficulty))
									}
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("benchmarks (%d):\n%s", len(benchmarks), strings.Join(lines, "\n"))})
									return m, nil
								}

								// /benchmark-run <id>: run a benchmark
								if strings.HasPrefix(text, "/benchmark-run ") {
									id := strings.TrimSpace(strings.TrimPrefix(text, "/benchmark-run "))
									if id == "" {
										m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /benchmark-run <id>"})
										return m, nil
									}
									b, err := m.benchmarkLab.GetBenchmark(id)
									if err != nil {
										m.err = err
										return m, nil
									}
									result, err := m.benchmarkLab.RunBenchmark(id, m.providerName, func(task string) (string, int, int, float64, error) {
										// Simulate running the benchmark via the provider
										// In a real implementation, this would send the task to the model
										opts := providers.ChatOptions{
											Model:       m.cfg.Model,
											Temperature: 0.7,
											MaxTokens:   m.cfg.MaxTokens,
										}
										chatResult, err := m.provider.Chat([]providers.Message{
											{Role: "user", Content: task},
										}, opts)
										if err != nil {
											return "", 0, 0, 0, err
										}
										return chatResult.Text, chatResult.InputTokens, chatResult.OutputTokens, float64(chatResult.InputTokens+chatResult.OutputTokens) * 3.0 / 1000000.0, nil
									})
									if err != nil {
										m.err = err
										return m, nil
									}
									statusIcon := "○"
									if result.Status == "passed" {
										statusIcon = "✓"
									} else {
										statusIcon = "✗"
									}
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("benchmark %s: %s %s (%.2fs, %.2f tokens, ~$%.4f)", b.ID, statusIcon, result.Status, result.Duration, float64(result.InputTokens+result.OutputTokens), result.CostUSD)})
									return m, nil
								}

								// /benchmark-results: list all results
								if text == "/benchmark-results" {
									results := m.benchmarkLab.GetResults()
									if len(results) == 0 {
										m.messages = append(m.messages, chatMessage{role: "system", content: "no benchmark results yet"})
										return m, nil
									}
									var lines []string
									for _, r := range results {
										statusIcon := "○"
										if r.Status == "passed" {
											statusIcon = "✓"
										} else if r.Status == "failed" {
											statusIcon = "✗"
										} else {
											statusIcon = "⚠"
										}
										lines = append(lines, fmt.Sprintf("  %s %s — %s (%.2fs, ~$%.4f)", statusIcon, r.BenchmarkID, r.Status, r.Duration, r.CostUSD))
									}
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("benchmark results (%d):\n%s", len(results), strings.Join(lines, "\n"))})
									return m, nil
								}

								// /benchmark-compare <model_a> <model_b>: compare two models
								if strings.HasPrefix(text, "/benchmark-compare ") {
									parts := strings.SplitN(strings.TrimPrefix(text, "/benchmark-compare "), " ", 2)
									if len(parts) < 2 {
										m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /benchmark-compare <model_a> <model_b>"})
										return m, nil
									}
									modelA := parts[0]
									modelB := parts[1]
									comp := m.benchmarkLab.CompareModels(modelA, modelB)
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("benchmark comparison:\\n%s vs %s:\\n  %s: %d passed, %d failed (%.1f%%)\\n  %s: %d passed, %d failed (%.1f%%)\\n  Cost: $%.4f vs $%.4f\\n  Duration: %.2fs vs %.2fs\\n  Tokens: %d vs %d",
										comp.ModelA, comp.ModelB,
										comp.ModelA, comp.PassedA, comp.FailedA, comp.PassRateA,
										comp.ModelB, comp.PassedB, comp.FailedB, comp.PassRateB,
										comp.CostA, comp.CostB,
										comp.DurationA, comp.DurationB,
										comp.TokensA, comp.TokensB)})
									return m, nil
									}

									// /browse <url>: navigate to a URL
									if strings.HasPrefix(text, "/browse ") {
									url := strings.TrimSpace(strings.TrimPrefix(text, "/browse "))
									if url == "" {
										m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /browse <url>"})
										return m, nil
									}
									if m.browserInst == nil {
										m.messages = append(m.messages, chatMessage{role: "system", content: "browser not available (Chrome not installed)"})
										return m, nil
									}
									if err := m.browserInst.Navigate(url); err != nil {
										m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("browse failed: %v", err)})
										return m, nil
									}
									title, _ := m.browserInst.Title()
									textContent, _ := m.browserInst.ExtractText()
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("browsed %s\\ntitle: %s\\ncontent: %.500s...", url, title, textContent)})
									return m, nil
									}

									// /screenshot: capture page screenshot
									if text == "/screenshot" {
									if m.browserInst == nil {
										m.messages = append(m.messages, chatMessage{role: "system", content: "browser not available (Chrome not installed)"})
										return m, nil
									}
									img, err := m.browserInst.Screenshot()
									if err != nil {
										m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("screenshot failed: %v", err)})
										return m, nil
									}
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("screenshot captured (%d bytes)", len(img))})
									return m, nil
									}

									// /fill <selector> <text>: fill an input field
									if strings.HasPrefix(text, "/fill ") {
									parts := strings.SplitN(strings.TrimPrefix(text, "/fill "), " ", 2)
									if len(parts) < 2 {
										m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /fill <selector> <text>"})
										return m, nil
									}
									if m.browserInst == nil {
										m.messages = append(m.messages, chatMessage{role: "system", content: "browser not available (Chrome not installed)"})
										return m, nil
									}
									if err := m.browserInst.Fill(parts[0], parts[1]); err != nil {
										m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("fill failed: %v", err)})
										return m, nil
									}
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("filled %s with %q", parts[0], parts[1])})
									return m, nil
									}

									// /click <selector>: click an element
									if strings.HasPrefix(text, "/click ") {
									selector := strings.TrimSpace(strings.TrimPrefix(text, "/click "))
									if selector == "" {
										m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /click <selector>"})
										return m, nil
									}
									if m.browserInst == nil {
										m.messages = append(m.messages, chatMessage{role: "system", content: "browser not available (Chrome not installed)"})
										return m, nil
									}
									if err := m.browserInst.Click(selector); err != nil {
										m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("click failed: %v", err)})
										return m, nil
									}
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("clicked %s", selector)})
									return m, nil
									}

									// /perf-stats: show performance statistics
									if text == "/perf-stats" {
									stats := m.perfEngine.Stats()
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("performance stats:\\nmetrics: %d\\nprofiles: %d\\nbottlenecks: %d\\nsuggestions: %d\\nbaselines: %d", stats.MetricCount, stats.ProfileCount, stats.BottleneckCount, stats.SuggestionCount, stats.BaselineCount)})
									return m, nil
									}

									// /perf-profiles: list performance profiles
									if text == "/perf-profiles" {
									profiles := m.perfEngine.GetProfiles()
									if len(profiles) == 0 {
										m.messages = append(m.messages, chatMessage{role: "system", content: "no performance profiles yet"})
										return m, nil
									}
									var lines []string
									for _, p := range profiles {
										lines = append(lines, fmt.Sprintf("  %s %s: avg=%.2f%s p95=%.2f%s count=%d min=%.2f max=%.2f", p.Operation, p.MetricType, p.Avg, p.Unit, p.P95, p.Unit, p.Count, p.Min, p.Max))
									}
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("performance profiles (%d):\\n%s", len(profiles), strings.Join(lines, "\\n"))})
									return m, nil
									}

									// /perf-bottlenecks: list detected bottlenecks
									if text == "/perf-bottlenecks" {
									bottlenecks := m.perfEngine.GetBottlenecks()
									if len(bottlenecks) == 0 {
										m.messages = append(m.messages, chatMessage{role: "system", content: "no bottlenecks detected"})
										return m, nil
									}
									var lines []string
									for _, b := range bottlenecks {
										lines = append(lines, fmt.Sprintf("  %s [%s] %s %s: %.1fx baseline (%d occurrences)", b.ID, b.Severity, b.Operation, b.MetricType, b.Ratio, b.Count))
										for _, s := range b.Suggestions {
											lines = append(lines, fmt.Sprintf("    • %s", s))
										}
									}
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("bottlenecks (%d):\\n%s", len(bottlenecks), strings.Join(lines, "\\n"))})
									return m, nil
									}

									// /perf-baseline <operation> <metric_type> <avg_value> <p95_value> <sample_size>: set baseline
									if strings.HasPrefix(text, "/perf-baseline ") {
									parts := strings.SplitN(strings.TrimPrefix(text, "/perf-baseline "), " ", 5)
									if len(parts) < 5 {
										m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /perf-baseline <operation> <metric_type> <avg_value> <p95_value> <sample_size>"})
										return m, nil
									}
									var avgVal, p95Val float64
									fmt.Sscanf(parts[2], "%f", &avgVal)
									fmt.Sscanf(parts[3], "%f", &p95Val)
									var sampleSize int
									fmt.Sscanf(parts[4], "%d", &sampleSize)
									m.perfEngine.SetBaseline(parts[0], performance.MetricType(parts[1]), avgVal, p95Val, sampleSize)
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("baseline set for %s %s", parts[0], parts[1])})
									return m, nil
									}

									// /perf-suggestions: generate optimization suggestions
									if text == "/perf-suggestions" {
									suggestions := m.perfEngine.GenerateSuggestions()
									if len(suggestions) == 0 {
										m.messages = append(m.messages, chatMessage{role: "system", content: "no optimization suggestions yet"})
										return m, nil
									}
									var lines []string
									for _, s := range suggestions {
										lines = append(lines, fmt.Sprintf("  %s [%s impact] %s (est. savings: %.1f%%)", s.ID, s.Impact, s.Description, s.EstimatedSavings))
									}
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("optimization suggestions (%d):\\n%s", len(suggestions), strings.Join(lines, "\\n"))})
									return m, nil
									}

									// /fa-stats: show failure analysis statistics
									if text == "/fa-stats" {
									stats := m.faEngine.Stats()
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("failure analysis stats:\\nerrors: %d\\nclusters: %d\\npatterns: %d\\nanalyses: %d\\nresolved: %d\\nunresolved: %d", stats.ErrorCount, stats.ClusterCount, stats.PatternCount, stats.AnalysisCount, stats.ResolvedCount, stats.UnresolvedCount)})
									return m, nil
									}

									// /fa-clusters: list error clusters
									if text == "/fa-clusters" {
									clusters := m.faEngine.GetClusters()
									if len(clusters) == 0 {
										m.messages = append(m.messages, chatMessage{role: "system", content: "no error clusters yet"})
										return m, nil
									}
									var lines []string
									for _, c := range clusters {
										status := "○"
										if c.Resolved {
											status = "✓"
										}
										lines = append(lines, fmt.Sprintf("  %s [%s] %s (occurrences: %d, severity: %s)", status, c.Severity, c.Signature, c.Occurrences, c.Severity))
										if c.PatternID != "" {
											lines = append(lines, fmt.Sprintf("    pattern: %s\\n    root cause: %s\\n    fix: %s", c.PatternID, c.RootCause, c.FixSuggestion))
										}
									}
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("error clusters (%d):\\n%s", len(clusters), strings.Join(lines, "\\n"))})
									return m, nil
									}

									// /fa-patterns: list known failure patterns
									if text == "/fa-patterns" {
									patterns := m.faEngine.GetPatterns()
									if len(patterns) == 0 {
										m.messages = append(m.messages, chatMessage{role: "system", content: "no failure patterns registered"})
										return m, nil
									}
									var lines []string
									for _, p := range patterns {
										lines = append(lines, fmt.Sprintf("  %s [%s] %s\\n    %s\\n    fix: %s", p.ID, p.Severity, p.Name, p.Description, p.FixSuggestion))
									}
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("failure patterns (%d):\\n%s", len(patterns), strings.Join(lines, "\\n"))})
									return m, nil
									}

									// /fa-resolve <cluster_id> <resolution>: mark a cluster as resolved
									if strings.HasPrefix(text, "/fa-resolve ") {
									parts := strings.SplitN(strings.TrimPrefix(text, "/fa-resolve "), " ", 2)
									if len(parts) < 2 {
										m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /fa-resolve <cluster_id> <resolution>"})
										return m, nil
									}
									clusterID := parts[0]
									resolution := parts[1]
									m.faEngine.ResolveCluster(clusterID, resolution)
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("cluster %s marked as resolved: %s", clusterID, resolution)})
									return m, nil
									}

									// /fa-record <message> <error_type> <severity>: record an error for analysis
									if strings.HasPrefix(text, "/fa-record ") {
									parts := strings.SplitN(strings.TrimPrefix(text, "/fa-record "), " ", 3)
									if len(parts) < 3 {
										m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /fa-record <message> <error_type> <severity>"})
										return m, nil
									}
									message := parts[0]
									errorType := parts[1]
									severity := parts[2]
									record := m.faEngine.RecordError(message, errorType, "", map[string]string{"source": "tui"}, severity)
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("error recorded: %s (cluster: %s)", record.ID, record.ClusterID)})
									return m, nil
									}

									// /evo-stats: show evolution statistics
									if text == "/evo-stats" {
									stats := m.evolution.Stats()
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("evolution stats:\\nskill usages: %d\\nskill stats: %d\\nrecommendations: %d\\ngaps: %d\\nmodifications: %d", stats.SkillUsageCount, stats.SkillStatCount, stats.RecommendationCount, stats.GapCount, stats.ModificationCount)})
									return m, nil
									}

									// /evo-skills: list skill evolution statistics
									if text == "/evo-skills" {
									stats := m.evolution.GetSkillStats()
									if len(stats) == 0 {
										m.messages = append(m.messages, chatMessage{role: "system", content: "no skill usage data yet"})
										return m, nil
									}
									var lines []string
									for _, s := range stats {
										lines = append(lines, fmt.Sprintf("  %s: %d uses, %.1f%% success, improvement score: %.1f", s.SkillName, s.TotalUses, s.SuccessRate, s.ImprovementScore))
									}
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("skill evolution (%d):\\n%s", len(stats), strings.Join(lines, "\\n"))})
									return m, nil
									}

									// /evo-recommendations: list evolution recommendations
									if text == "/evo-recommendations" {
									recs := m.evolution.GetRecommendations()
									if len(recs) == 0 {
										m.messages = append(m.messages, chatMessage{role: "system", content: "no evolution recommendations yet"})
										return m, nil
									}
									var lines []string
									for _, r := range recs {
										lines = append(lines, fmt.Sprintf("  %s [%s] %s\\n    %s\\n    confidence: %.0f%%, priority: %s", r.ID, r.Priority, r.Title, r.Description, r.Confidence*100, r.Priority))
									}
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("evolution recommendations (%d):\\n%s", len(recs), strings.Join(lines, "\\n"))})
									return m, nil
									}

									// /evo-gaps: list architecture gaps
									if text == "/evo-gaps" {
									gaps := m.evolution.GetGaps()
									if len(gaps) == 0 {
										m.messages = append(m.messages, chatMessage{role: "system", content: "no architecture gaps identified"})
										return m, nil
									}
									var lines []string
									for _, g := range gaps {
										lines = append(lines, fmt.Sprintf("  %s [%s] %s\\n    %s\\n    solution: %s", g.ID, g.Priority, g.Capability, g.Description, g.ProposedSolution))
									}
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("architecture gaps (%d):\\n%s", len(gaps), strings.Join(lines, "\\n"))})
									return m, nil
									}

									// /evo-mods: list proposed self-modifications
									if text == "/evo-mods" {
									mods := m.evolution.GetModifications()
									if len(mods) == 0 {
										m.messages = append(m.messages, chatMessage{role: "system", content: "no proposed self-modifications"})
										return m, nil
									}
									var lines []string
									for _, mod := range mods {
										status := "pending"
										if mod.Approved {
											status = "approved"
										}
										if mod.Applied {
											status = "applied"
										}
										lines = append(lines, fmt.Sprintf("  %s [%s] %s\\n    %s\\n    safety: %s, risk: %s", mod.ID, status, mod.Title, mod.Description, mod.SafetyCheck, mod.RiskLevel))
									}
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("self-modifications (%d):\\n%s", len(mods), strings.Join(lines, "\\n"))})
									return m, nil
									}

									// /evo-safety: run safety checks on pending modifications
									if text == "/evo-safety" {
									m.evolution.RunSafetyCheck()
									mods := m.evolution.GetModifications()
									passed := 0
									failed := 0
									pending := 0
									for _, mod := range mods {
										switch mod.SafetyCheck {
										case "passed":
											passed++
										case "failed":
											failed++
										default:
											pending++
										}
									}
									m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("safety check complete: %d passed, %d failed, %d pending", passed, failed, pending)})
									return m, nil
									}

									// /evo-generate: generate recommendations from current data
									if text == "/evo-generate" {
										recs := m.evolution.GenerateRecommendations()
										m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("generated %d evolution recommendations", len(recs))})
										return m, nil
									}

									// /plugins: list discovered plugins
									if text == "/plugins" {
										manifests := m.pluginMgr.GetManifests()
										if len(manifests) == 0 {
											m.messages = append(m.messages, chatMessage{role: "system", content: "no plugins discovered"})
											return m, nil
										}
										var lines []string
										for _, man := range manifests {
											status := "discovered"
											if m.pluginMgr.IsEnabled(man.Name) {
												status = "enabled"
											}
											lines = append(lines, fmt.Sprintf("  %s v%s [%s] %s\\n    permissions: %s", man.Name, man.Version, status, man.Description, strings.Join(man.Permissions, ", ")))
										}
										m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("plugins (%d):\\n%s", len(manifests), strings.Join(lines, "\\n"))})
										return m, nil
									}

									// /plugin-start <name>: start a plugin
									if strings.HasPrefix(text, "/plugin-start ") {
										name := strings.TrimSpace(strings.TrimPrefix(text, "/plugin-start "))
										if name == "" {
											m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /plugin-start <name>"})
											return m, nil
										}
										if err := m.pluginMgr.Start(name); err != nil {
											m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("failed to start plugin %s: %v", name, err)})
											return m, nil
										}
										m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("plugin %s started", name)})
										return m, nil
									}

									// /plugin-stop <name>: stop a plugin
									if strings.HasPrefix(text, "/plugin-stop ") {
										name := strings.TrimSpace(strings.TrimPrefix(text, "/plugin-stop "))
										if name == "" {
											m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /plugin-stop <name>"})
											return m, nil
										}
										if err := m.pluginMgr.Stop(name); err != nil {
											m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("failed to stop plugin %s: %v", name, err)})
											return m, nil
										}
										m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("plugin %s stopped", name)})
										return m, nil
									}

									// /plugin-stats: show plugin statistics
									if text == "/plugin-stats" {
										stats := m.pluginMgr.Stats()
										m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("plugin stats:\\ndiscovered: %d\\nstarted: %d\\nenabled: %d\\ndisabled: %d", stats.Discovered, stats.Started, stats.Enabled, stats.Disabled)})
										return m, nil
										}

										// /team-init <project_name>: initialize a team project
										if strings.HasPrefix(text, "/team-init ") {
										projectName := strings.TrimSpace(strings.TrimPrefix(text, "/team-init "))
										if projectName == "" {
											m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /team-init <project_name>"})
											return m, nil
										}
										if err := m.teamCoordinator.InitializeProject("proj-1", projectName); err != nil {
											m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("failed to initialize project: %v", err)})
											return m, nil
										}
										m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("team project '%s' initialized", projectName)})
										return m, nil
										}

										// /team-blueprint: show shared project blueprint
										if text == "/team-blueprint" {
										bp := m.teamBlueprint.GetBlueprint()
										if bp.ID == "" {
											m.messages = append(m.messages, chatMessage{role: "system", content: "no project blueprint yet. Use /team-init <name> to create one."})
											return m, nil
										}
										stats := m.teamBlueprint.Stats()
										m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("blueprint: %s\\nmodules: %d (completed: %d, in_progress: %d, unassigned: %d)\\nmembers: %d\\npending changes: %d", bp.Name, stats.ModuleCount, stats.CompletedCount, stats.InProgressCount, stats.UnassignedCount, stats.MemberCount, stats.PendingChanges)})
										return m, nil
										}

										// /team-tasks: list all modules and assignments
										if text == "/team-tasks" {
										modules := m.teamBlueprint.GetAllModules()
										if len(modules) == 0 {
											m.messages = append(m.messages, chatMessage{role: "system", content: "no modules defined yet"})
											return m, nil
										}
										var lines []string
										for _, mod := range modules {
											assignee := "unassigned"
											if mod.AssignedTo != "" {
												assignee = mod.AssignedToName
											}
											lines = append(lines, fmt.Sprintf("  %s [%s] %s → %s (complexity: %d)", mod.ID, mod.Status, mod.Name, assignee, mod.Complexity))
										}
										m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("modules (%d):\\n%s", len(modules), strings.Join(lines, "\\n"))})
										return m, nil
										}

										// /team-claim <module_id>: claim a module for yourself
										if strings.HasPrefix(text, "/team-claim ") {
										moduleID := strings.TrimSpace(strings.TrimPrefix(text, "/team-claim "))
										if moduleID == "" {
											m.messages = append(m.messages, chatMessage{role: "system", content: "usage: /team-claim <module_id>"})
											return m, nil
										}
										if err := m.teamBlueprint.AssignModule(moduleID, "member-1", "Team Member", "ezhilan-member-1"); err != nil {
											m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("failed to claim module: %v", err)})
											return m, nil
										}
										m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("module %s claimed", moduleID)})
										return m, nil
										}

										// /team-alloc-suggest: get task allocation suggestions
										if text == "/team-alloc-suggest" {
										result := m.teamAllocator.Allocate()
										if len(result.Suggestions) == 0 {
											m.messages = append(m.messages, chatMessage{role: "system", content: "no allocation suggestions available"})
											return m, nil
										}
										var lines []string
										for _, s := range result.Suggestions {
											lines = append(lines, fmt.Sprintf("  %s → %s (confidence: %.0f%%, %s)", s.ModuleName, s.SuggestedMemberName, s.Confidence*100, s.Priority))
										}
										m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("allocation suggestions (%d):\\n%s", len(result.Suggestions), strings.Join(lines, "\\n"))})
										return m, nil
										}

										// /team-contracts: list contracts
										if text == "/team-contracts" {
										contracts := m.teamContract.GetAllContracts()
										if len(contracts) == 0 {
											m.messages = append(m.messages, chatMessage{role: "system", content: "no contracts defined yet"})
											return m, nil
										}
										var lines []string
										for _, con := range contracts {
											lines = append(lines, fmt.Sprintf("  %s [%s] %s ↔ %s (%s)", con.ID, con.Status, con.ModuleA, con.ModuleB, con.Type))
										}
										m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("contracts (%d):\\n%s", len(contracts), strings.Join(lines, "\\n"))})
										return m, nil
										}

										// /team-messages: show recent messages
										if text == "/team-messages" {
										msgs := m.teamMessaging.GetAllMessages("proj-1")
										if len(msgs) == 0 {
											m.messages = append(m.messages, chatMessage{role: "system", content: "no messages yet"})
											return m, nil
										}
										var lines []string
										for _, msg := range msgs {
											if len(lines) >= 10 {
												break
											}
											lines = append(lines, fmt.Sprintf("  %s → %s: %s", msg.FromName, msg.ToName, msg.Content))
										}
										m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("recent messages (%d):\\n%s", len(msgs), strings.Join(lines, "\\n"))})
										return m, nil
										}

										// /team-progress: show integration progress
										if text == "/team-progress" {
										state := m.teamCoordinator.GetProjectState()
										if state.ProjectID == "" {
											m.messages = append(m.messages, chatMessage{role: "system", content: "no project initialized. Use /team-init <name>."})
											return m, nil
										}
										stats := m.teamCoordinator.Stats()
										m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("integration progress: %.0f%%\\nphase: %s\\nmodules: %d/%d completed\\nintegrated: %d/%d\\nblocked: %d\\nactive conflicts: %d", stats.OverallProgress*100, stats.Phase, stats.CompletedModules, stats.ModuleCount, stats.IntegratedModules, stats.ModuleCount, stats.BlockedModules, stats.ActiveConflicts)})
										return m, nil
										}

										// /team-conflicts: show open conflicts
										if text == "/team-conflicts" {
										conflicts := m.teamIntegration.GetOpenConflicts()
										if len(conflicts) == 0 {
											m.messages = append(m.messages, chatMessage{role: "system", content: "no open conflicts"})
											return m, nil
										}
										var lines []string
										for _, conf := range conflicts {
											lines = append(lines, fmt.Sprintf("  %s [%s] %s ↔ %s: %s", conf.ID, conf.Severity, conf.ModuleA, conf.ModuleB, conf.Description))
										}
										m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("open conflicts (%d):\\n%s", len(conflicts), strings.Join(lines, "\\n"))})
										return m, nil
										}

										// /team-integration: show integration tasks
										if text == "/team-integration" {
										tasks := m.teamIntegration.GetAllIntegrationTasks()
										if len(tasks) == 0 {
											m.messages = append(m.messages, chatMessage{role: "system", content: "no integration tasks yet"})
											return m, nil
										}
										var lines []string
										for _, task := range tasks {
											lines = append(lines, fmt.Sprintf("  %s [%s] %s", task.ID, task.Status, task.Name))
										}
										m.messages = append(m.messages, chatMessage{role: "system", content: fmt.Sprintf("integration tasks (%d):\\n%s", len(tasks), strings.Join(lines, "\\n"))})
										return m, nil
										}

										m.messages = append(m.messages, chatMessage{role: "user", content: text})
			m.loading = true
			m.toolIter = 0

			// Persist the user turn.
			m.sess.Append(session.Turn{
				ID:        newTurnID(),
				Timestamp: time.Now(),
				Prompt:    text,
			})
			m.contextMgr.AddTurn(&context.Turn{
				ID:        newTurnID(),
				Timestamp: time.Now(),
				Role:      "user",
				Content:   text,
				Tokens:    context.EstimateTokens(text),
			})
			if err := m.sess.Save(m.ezhDir); err != nil {
				m.err = err
				m.loading = false
				return m, nil
			}

			return m, m.runToolLoop(text)

		}

	case responseMsg:
		m.loading = false
		m.costTracker.Add(msg.inputTokens, msg.outputTokens)
		m.contextMgr.AddTurn(&context.Turn{
			ID:        newTurnID(),
			Timestamp: time.Now(),
			Role:      "assistant",
			Content:   msg.text,
			Tokens:    context.EstimateTokens(msg.text),
		})
		if m.costTracker.OverBudget() {
			m.err = fmt.Errorf("cost budget of $%.2f exceeded (spent $%.2f)", m.cfg.CostBudget, m.costTracker.Spent())
			m.loading = false
			return m, nil
		}
		if msg.err != nil {
			m.err = msg.err
			m.messages = append(m.messages, chatMessage{role: "system", content: "error: " + msg.err.Error()})
			m.sess.Append(session.Turn{
				ID:        newTurnID(),
				Timestamp: time.Now(),
				Prompt:    "",
				Response:  "error: " + msg.err.Error(),
			})
			_ = m.sess.Save(m.ezhDir)
			return m, nil
		}

		// Display assistant text if any.
		if msg.text != "" {
			m.messages = append(m.messages, chatMessage{role: "assistant", content: msg.text})
		}

		// If the provider wants tool calls, execute them and loop back.
		if len(msg.toolCalls) > 0 {
			m.toolIter++
			if m.toolIter > maxToolIters {
				m.err = fmt.Errorf("tool loop exceeded %d iterations", maxToolIters)
				m.loading = false
				return m, nil
			}
			m.loading = true
			return m, m.executeToolCalls(msg.toolCalls)
		}

		// Text-only response: finalize the turn.
		if len(m.sess.Transcript) > 0 {
			last := &m.sess.Transcript[len(m.sess.Transcript)-1]
			last.Response = msg.text
		} else {
			m.sess.Append(session.Turn{
				ID:        newTurnID(),
				Timestamp: time.Now(),
				Prompt:    "",
				Response:  msg.text,
			})
		}
		_ = m.sess.Save(m.ezhDir)
		return m, nil

	case toolMsg:
		// Render the tool call result.
		if msg.err != nil {
			m.messages = append(m.messages, chatMessage{role: "system", content: "tool " + msg.name + " failed: " + msg.err.Error()})
		} else {
			m.messages = append(m.messages, chatMessage{role: "system", content: "tool " + msg.name + ": " + msg.result})
		}
		// Feed result back to the provider as a tool message and continue the loop.
		m.loading = true
		return m, m.continueToolLoop(msg)

	case tickMsg:
		return m, tickCmd()

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.input.Width = msg.Width - 4
		return m, nil
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// runToolLoop starts the provider<->tool loop for a user message.
func (m model) runToolLoop(userText string) tea.Cmd {
	msgs := m.contextMsg()
	opts := providers.ChatOptions{
		Model:       m.cfg.Model,
		Temperature: m.cfg.Temperature,
		MaxTokens:   m.cfg.MaxTokens,
		Tools:       append(m.tools.ToolDefs(), m.mcpToolDefs()...),
	}
	return providerCmd(m.provider, msgs, opts)
}

// contextMsg returns provider messages from the context manager.
func (m model) contextMsg() []providers.Message {
	turns := m.contextMgr.GetContext()
	msgs := make([]providers.Message, 0, len(turns))
	for _, t := range turns {
		msgs = append(msgs, providers.Message{
			Role:       t.Role,
			Content:    t.Content,
			ToolCallID: "", // tool call IDs handled separately in tool results
		})
	}
	return msgs
}

// mcpToolDefs returns MCP tool defs, or nil if no MCP manager.
func (m model) mcpToolDefs() []providers.ToolDef {
	if m.mcp == nil {
		return nil
	}
	return m.mcp.ToolDefs()
}

// continueToolLoop feeds a tool result back to the provider and continues the loop.
func (m model) continueToolLoop(msg toolMsg) tea.Cmd {
	role := "tool"
	content := msg.result
	if msg.err != nil {
		content = "error: " + msg.err.Error()
	}
	m.contextMgr.AddTurn(&context.Turn{
		ID:        newTurnID(),
		Timestamp: time.Now(),
		Role:      "tool",
		Content:   content,
		Tokens:    context.EstimateTokens(content),
	})
	m.sess.Append(session.Turn{
		ID:        newTurnID(),
		Timestamp: time.Now(),
		Prompt:    "tool " + msg.name + " -> " + content,
		Response:  "",
	})
	_ = m.sess.Save(m.ezhDir)

	msgs := m.contextMsg()
	// Append the tool result as a tool message.
	msgs = append(msgs, providers.Message{
		Role:       role,
		Content:    content,
		ToolCallID: msg.id,
	})

	opts := providers.ChatOptions{
		Model:       m.cfg.Model,
		Temperature: m.cfg.Temperature,
		MaxTokens:   m.cfg.MaxTokens,
		Tools:       append(m.tools.ToolDefs(), m.mcpToolDefs()...),
	}
	return providerCmd(m.provider, msgs, opts)
}

// executeToolCalls runs each tool call from the provider and returns results as toolMsgs.
func (m *model) executeToolCalls(calls []providers.ToolCall) tea.Cmd {
	cmds := make([]tea.Cmd, 0, len(calls))
	for _, call := range calls {
		cmds = append(cmds, m.toolExecCmd(call))
	}
	return tea.Batch(cmds...)
}

// toolExecCmd returns a tea.Cmd that executes one tool call using the model's registry.
// Namespaced calls (e.g. "filesystem/read_file") route to MCP servers; others to native tools.
func (m *model) toolExecCmd(call providers.ToolCall) tea.Cmd {
	return func() tea.Msg {
		args := parseArgs(call.Arguments)

		// Approval gate: check if this tool call needs user approval.
		if m.approvalGate.RequiresApproval(call.Name) {
			// Store the pending call so /approve can execute it later.
			m.pendingCall = &call
			return toolMsg{id: call.ID, name: call.Name, result: "", err: fmt.Errorf("approval required for tool %s — use /approve to confirm", call.Name)}
		}

		// Auto-checkpoint before file-write tools (native or MCP) so /undo can revert.
		if isWriteTool(call.Name) {
			if path, ok := args["path"]; ok {
				if content, err := os.ReadFile(path); err == nil {
					msg := "auto-checkpoint before " + call.Name
					if m.mcp != nil && strings.Contains(call.Name, "/") {
						// MCP write tools operate server-side; snapshot the local path if it exists.
						m.ckpt.Create(map[string]string{path: string(content)}, msg)
					} else {
						m.ckpt.Create(map[string]string{path: string(content)}, msg)
					}
				}
			}
		}

		var result string
		var err error
		if m.mcp != nil && strings.Contains(call.Name, "/") {
			result, err = m.mcp.Execute(call.Name, args)
		} else {
			result, err = m.tools.Execute(call.Name, args)
		}
		return toolMsg{id: call.ID, name: call.Name, result: result, err: err}
	}
}

func isWriteTool(name string) bool {
	return name == "write_file" || name == "multi_edit" || strings.HasSuffix(name, "/write_file") || strings.HasSuffix(name, "/multi_edit")
}

// parseArgs parses a JSON object string into a map[string]string.
func parseArgs(s string) map[string]string {
	args := make(map[string]string)
	if s == "" {
		return args
	}
	var raw map[string]interface{}
	if err := json.Unmarshal([]byte(s), &raw); err != nil {
		args["_raw"] = s
		return args
	}
	for k, v := range raw {
		switch tv := v.(type) {
		case string:
			args[k] = tv
		default:
			args[k] = fmt.Sprintf("%v", tv)
		}
	}
	return args
}

// toProviderMessages converts the transcript into provider messages.
func (m model) toProviderMessages() []providers.Message {
	msgs := make([]providers.Message, 0, len(m.sess.Transcript))
	for _, t := range m.sess.Transcript {
		if t.Prompt != "" {
			msgs = append(msgs, providers.Message{Role: "user", Content: t.Prompt})
		}
		if t.Response != "" {
			msgs = append(msgs, providers.Message{Role: "assistant", Content: t.Response})
		}
	}
	return msgs
}

// View renders the TUI with a split-pane layout: file tree on left, chat on right.
func (m model) View() string {
	if m.quitting {
		return ""
	}

	// Build file tree panel
	treeView := m.renderFileTree()

	// Build chat panel
	chatView := m.renderChat()

	// Combine side by side using lipgloss
	combined := lipgloss.JoinHorizontal(lipgloss.Top, treeView, chatView)

	return styleBorder.Render(combined)
}

// renderFileTree renders the left panel with the file tree.
func (m model) renderFileTree() string {
	var b strings.Builder

	// Panel header
	header := styleSystem.Render("📁 Files")
	if m.focusTree {
		header = styleSystem.Render("📁 Files [FOCUS]")
	}
	b.WriteString(header + "\n")

	// Tree nodes
	styleDir := lipgloss.NewStyle().Foreground(lipgloss.Color("12")).Bold(true) // blue
	styleFile := lipgloss.NewStyle().Foreground(lipgloss.Color("244"))           // gray
	styleCursor := lipgloss.NewStyle().Background(lipgloss.Color("8")).Foreground(lipgloss.Color("15"))

	for i, node := range m.fileTree.Flat() {
		prefix := "  "
		for j := 0; j < node.Level; j++ {
			prefix += "  "
		}

		icon := "📄"
		if node.IsDir {
			icon = "📁"
		}
		if node.IsDir && !node.Expanded {
			icon = "▸ 📁"
		}
		if node.IsDir && node.Expanded {
			icon = "▾ 📁"
		}

		line := prefix + icon + " " + node.Name
		if node.IsDir {
			line = styleDir.Render(line)
		} else {
			line = styleFile.Render(line)
		}

		if i == m.fileTree.CursorIndex() {
			line = styleCursor.Render(line)
		}

		b.WriteString(line + "\n")
	}

	// Panel footer
	b.WriteString("\n")
	b.WriteString(styleMuted.Render("↑/↓ navigate • → expand • ← collapse • Tab toggle focus"))

	return styleBorder.Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("240")).Render(b.String())
}

// renderChat renders the right panel with the chat transcript.
func (m model) renderChat() string {
	var b strings.Builder

	// Panel header
	header := styleSystem.Render("💬 Chat")
	if !m.focusTree {
		header = styleSystem.Render("💬 Chat [FOCUS]")
	}
	b.WriteString(header + "\n")

	// Cost / session info
	if m.costTracker.InputTokens() > 0 || m.costTracker.OutputTokens() > 0 {
		b.WriteString(styleMuted.Render(fmt.Sprintf("tokens: %d in / %d out — ~$%.4f",
			m.costTracker.InputTokens(), m.costTracker.OutputTokens(), m.costTracker.Spent())) + "\n")
		if m.costTracker.OverBudget() {
			b.WriteString(styleError.Render(" [BUDGET EXCEEDED]") + "\n")
		}
	}
	// Context budget
	ctxBudget := m.contextMgr.GetBudget()
	if ctxBudget.UsedTokens > 0 {
		ctxPct := float64(ctxBudget.UsedTokens) / float64(ctxBudget.MaxTokens) * 100
		b.WriteString(styleMuted.Render(fmt.Sprintf("context: %d/%d tokens (%.0f%%)",
			ctxBudget.UsedTokens, ctxBudget.MaxTokens, ctxPct)) + "\n")
		if ctxBudget.UsedTokens > ctxBudget.WarningLimit {
			b.WriteString(styleError.Render(" [CONTEXT BUDGET NEAR LIMIT]") + "\n")
		}
	}
	b.WriteString(styleMuted.Render("session: "+m.sess.ID) + "\n\n")

	// Transcript
	for _, cm := range m.messages {
		switch cm.role {
		case "user":
			b.WriteString(styleUser.Render("> You: ") + cm.content + "\n\n")
		case "assistant":
			b.WriteString(styleAssistant.Render("> Ezhilan: ") + cm.content + "\n\n")
		case "system":
			b.WriteString(styleSystem.Render("> " + cm.content) + "\n\n")
		}
	}

	// Error line
	if m.err != nil {
		b.WriteString(styleError.Render("error: " + m.err.Error()) + "\n\n")
		m.err = nil
	}

	// Footer / input
	b.WriteString("\n" + m.input.View())

	return styleBorder.Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("240")).Render(b.String())
}

// providerCmd is a tea.Cmd that calls the provider asynchronously.
func providerCmd(p providers.Provider, msgs []providers.Message, opts providers.ChatOptions) tea.Cmd {
	return func() tea.Msg {
		result, err := p.Chat(msgs, opts)
		return responseMsg{text: result.Text, toolCalls: result.ToolCalls, inputTokens: result.InputTokens, outputTokens: result.OutputTokens, err: err}
	}
}

// tickCmd returns a periodic tick command.
func tickCmd() tea.Cmd {
	return tea.Tick(time.Millisecond*100, func(t time.Time) tea.Msg {
		return tickMsg{time: t}
	})
}

// newTurnID generates a short unique id for a turn.
func newTurnID() string {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "turn"
	}
	return hex.EncodeToString(b)
}
