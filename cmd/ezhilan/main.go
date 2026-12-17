package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"ezhilan/internal/team/client"
	"ezhilan/internal/core"
	"ezhilan/internal/dashboard"
	"ezhilan/internal/team/server"
	"ezhilan/internal/setup"
	"ezhilan/internal/tui"
)

func main() {
	cmd := flag.String("cmd", "run", "command: run | init | version | resume | dashboard | team-serve | team-join")
	sessionID := flag.String("session", "", "session id to resume (used with resume)")
	dashboardAddr := flag.String("dashboard-addr", "127.0.0.1:8765", "dashboard server listen address")

	// team serve flags
	teamDB := flag.String("team-db", "", "team sync server database path (default ~/.ezhilan/team.db)")
	teamAddr := flag.String("team-addr", "127.0.0.1:8765", "team sync server listen address")

	// team coordination flags (one-shot HTTP API commands)
	teamServerHTTP := flag.String("team-server-http", "http://127.0.0.1:8765", "team sync server HTTP base URL")
	teamProjectID := flag.String("team-project-id", "", "project id for team commands")
	teamMemberID := flag.String("team-member-id", "", "your member id for team commands")
	teamMemberName := flag.String("team-member-name", "", "your display name for team commands")

	flag.Parse()

	switch *cmd {
	case "version":
		fmt.Println("Ezhilan v0.2.0")
	case "init":
		if err := core.InitProject(); err != nil {
			fmt.Fprintf(os.Stderr, "init failed: %v\n", err)
			os.Exit(1)
		}
	case "run":
		p, err := core.NewDefaultProvider()
		if err != nil {
			fmt.Fprintf(os.Stderr, "run failed: %v\n", err)
			os.Exit(1)
		}
		if err := tui.Run(p, ""); err != nil {
			fmt.Fprintf(os.Stderr, "run failed: %v\n", err)
			os.Exit(1)
		}
	case "resume":
		if *sessionID == "" {
			fmt.Fprintf(os.Stderr, "resume requires --session <id>\n")
			os.Exit(2)
		}
		p, err := core.NewDefaultProvider()
		if err != nil {
			fmt.Fprintf(os.Stderr, "resume failed: %v\n", err)
			os.Exit(1)
		}
		if err := tui.Run(p, *sessionID); err != nil {
			fmt.Fprintf(os.Stderr, "run failed: %v\n", err)
			os.Exit(1)
		}
	case "dashboard":
		srv := dashboard.NewServer()
		go srv.Hub().Run()
		if err := srv.Start(*dashboardAddr); err != nil {
			fmt.Fprintf(os.Stderr, "dashboard failed: %v\n", err)
			os.Exit(1)
		}
	case "setup":
		if err := setup.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "setup failed: %v\n", err)
			os.Exit(1)
		}
	case "team-serve":
		runTeamServe(*teamDB, *teamAddr)
	case "team-join":
		if len(flag.Args()) == 0 {
			fmt.Fprintf(os.Stderr, "team-join: usage: ezhilan team-join <invite-code>\n")
			os.Exit(2)
		}
		runTeamJoin(*teamServerHTTP, *teamMemberID, *teamMemberName, flag.Args()[0])
	case "team-tasks":
		runTeamTasks(*teamServerHTTP, *teamProjectID)
	case "team-claim":
		if len(flag.Args()) < 1 {
			fmt.Fprintf(os.Stderr, "team-claim: usage: ezhilan team-claim <task-id>\n")
			os.Exit(2)
		}
		runTeamClaim(*teamServerHTTP, *teamProjectID, *teamMemberID, flag.Args()[0])
	case "team-intent":
		if len(flag.Args()) < 1 {
			fmt.Fprintf(os.Stderr, "team-intent: usage: ezhilan team-intent <file-path> [intent]\n")
			os.Exit(2)
		}
		intent := "edit"
		if len(flag.Args()) >= 2 {
			intent = flag.Args()[1]
		}
		runTeamIntent(*teamServerHTTP, *teamProjectID, *teamMemberID, flag.Args()[0], intent)
	case "team-decision":
		if len(flag.Args()) < 1 {
			fmt.Fprintf(os.Stderr, "team-decision: usage: ezhilan team-decision <text>\n")
			os.Exit(2)
		}
		runTeamDecision(*teamServerHTTP, *teamProjectID, *teamMemberID, strings.Join(flag.Args(), " "))
	case "team-handoff":
		if len(flag.Args()) < 3 {
			fmt.Fprintf(os.Stderr, "team-handoff: usage: ezhilan team-handoff <task-id> <to-member-id> <content>\n")
			os.Exit(2)
		}
		runTeamHandoff(*teamServerHTTP, *teamProjectID, *teamMemberID, flag.Args()[0], flag.Args()[1], strings.Join(flag.Args()[2:], " "))
	case "team-announce":
		if len(flag.Args()) < 2 {
			fmt.Fprintf(os.Stderr, "team-announce: usage: ezhilan team-announce <summary> <details>\n")
			os.Exit(2)
		}
		runTeamAnnounce(*teamServerHTTP, *teamProjectID, *teamMemberID, flag.Args()[0], strings.Join(flag.Args()[1:], " "))
	case "team-context":
		runTeamContext(*teamServerHTTP, *teamProjectID)
	case "team-worktrees":
		runTeamWorktrees(*teamServerHTTP, *teamProjectID)
	case "team-roles":
		runTeamRoles(*teamServerHTTP, *teamProjectID)
	case "team-pending-ops":
		runTeamPendingOps(*teamServerHTTP, *teamProjectID, *teamMemberID)
	case "team-submit-pending-op":
		if len(flag.Args()) < 3 {
			fmt.Fprintf(os.Stderr, "team-submit-pending-op: usage: ezhilan team-submit-pending-op <op-type> <op-payload> <idempotency-key>\n")
			os.Exit(2)
		}
		runTeamSubmitPendingOp(*teamServerHTTP, *teamProjectID, *teamMemberID, flag.Args()[0], flag.Args()[1], flag.Args()[2])
	case "team-worktree-create":
		if len(flag.Args()) < 3 {
			fmt.Fprintf(os.Stderr, "team-worktree-create: usage: ezhilan team-worktree-create <task-id> <branch> <worktree-path>\n")
			os.Exit(2)
		}
		runTeamWorktreeCreate(*teamServerHTTP, *teamProjectID, *teamMemberID, flag.Args()[0], flag.Args()[1], flag.Args()[2])
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", *cmd)
		os.Exit(2)
	}
}

func runTeamServe(dbPath, addr string) {
	if dbPath == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintf(os.Stderr, "team-serve: get home dir: %v\n", err)
			os.Exit(1)
		}
		dbPath = home + "/.ezhilan/team.db"
	}
	apiKey := os.Getenv("EZHILAN_TEAM_API_KEY")
	srv, err := server.NewStoreAndServer(dbPath, addr, apiKey)
	if err != nil {
		fmt.Fprintf(os.Stderr, "team-serve: create server: %v\n", err)
		os.Exit(1)
	}
	log.Printf("Ezhilan Team Sync Server starting on %s (db: %s)", addr, dbPath)
	if apiKey != "" {
		log.Printf("API key auth: enabled (mutating routes require Authorization header)")
	} else {
		log.Printf("API key auth: disabled (set EZHILAN_TEAM_API_KEY to enable)")
	}
	if err := srv.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "team-serve: server stopped: %v\n", err)
		os.Exit(1)
	}
}

func runTeamJoin(serverURL, memberID, memberName, inviteCode string) {
	// Validate invite code against the server to get the real project ID.
	httpURL := serverURL
	if strings.HasPrefix(httpURL, "ws://") {
		httpURL = "http://" + strings.TrimPrefix(httpURL, "ws://")
	} else if strings.HasPrefix(httpURL, "wss://") {
		httpURL = "https://" + strings.TrimPrefix(httpURL, "wss://")
	}
	httpURL = strings.TrimSuffix(httpURL, "/ws")

	resp, err := http.Get(httpURL + "/api/v1/invite/" + inviteCode + "/validate")
	if err != nil {
		fmt.Fprintf(os.Stderr, "team-join: validate invite: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		fmt.Fprintf(os.Stderr, "team-join: read validate response: %v\n", err)
		os.Exit(1)
	}
	if resp.StatusCode >= 400 {
		fmt.Fprintf(os.Stderr, "team-join: invalid invite code: %s\n", string(body))
		os.Exit(1)
	}
	var validateResp struct {
		ProjectID string `json:"project_id"`
		Code      string `json:"code"`
	}
	if err := json.Unmarshal(body, &validateResp); err != nil {
		fmt.Fprintf(os.Stderr, "team-join: unmarshal validate response: %v\n", err)
		os.Exit(1)
	}
	projectID := validateResp.ProjectID

	if memberID == "" {
		memberID = "member-" + inviteCode[:8]
	}
	if memberName == "" {
		memberName = memberID
	}

	cfg := client.Config{
		ServerURL:   serverURL,
		ProjectID:   projectID,
		MemberID:    memberID,
		MemberName:  memberName,
		HeartbeatInterval: 5 * time.Second,
	}
	c := client.New(cfg)
	if err := c.Connect(serverURL, 0); err != nil {
		fmt.Fprintf(os.Stderr, "team-join: connect: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	// Set up event handlers.
	c.OnPresenceUpdate = func(presences []client.Presence) {
		log.Printf("team-join: presence update (%d members online)", len(presences))
		for _, p := range presences {
			if p.Online {
				log.Printf("  online: %s (task=%s, file=%s)", p.MemberID, p.CurrentTask, p.EditingFile)
			}
		}
	}
	c.OnFileIntent = func(fi client.FileIntent) {
		log.Printf("team-join: file intent: %s is editing %s (%s)", fi.MemberID, fi.FilePath, fi.Intent)
	}
	c.OnDecisionCreated = func(d client.Decision) {
		log.Printf("team-join: new decision: %s", d.Content)
	}
	c.OnTaskClaimed = func(taskID, memberID string) {
		log.Printf("team-join: task %s claimed by %s", taskID, memberID)
	}

	log.Printf("team-join: joined project %s as %s. Press Ctrl+C to leave.", projectID, memberID)

	// Keep running until interrupted.
	select {}
}

func runTeamTasks(serverURL, projectID string) {
	if projectID == "" {
		fmt.Fprintf(os.Stderr, "team-tasks: --team-project-id is required\n")
		os.Exit(2)
	}
	resp, err := http.Get(serverURL + "/api/v1/projects/" + projectID + "/tasks")
	if err != nil {
		fmt.Fprintf(os.Stderr, "team-tasks: get tasks: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		fmt.Fprintf(os.Stderr, "team-tasks: %s\n", string(body))
		os.Exit(1)
	}
	fmt.Print(string(body))
}

func runTeamClaim(serverURL, projectID, memberID, taskID string) {
	if projectID == "" || memberID == "" {
		fmt.Fprintf(os.Stderr, "team-claim: --team-project-id and --team-member-id are required\n")
		os.Exit(2)
	}
	req := map[string]string{"member_id": memberID}
	data, _ := json.Marshal(req)
	resp, err := http.Post(serverURL+"/api/v1/projects/"+projectID+"/tasks/"+taskID+"/claim", "application/json", strings.NewReader(string(data)))
	if err != nil {
		fmt.Fprintf(os.Stderr, "team-claim: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		fmt.Fprintf(os.Stderr, "team-claim: %s\n", string(body))
		os.Exit(1)
	}
	fmt.Print(string(body))
}

func runTeamIntent(serverURL, projectID, memberID, filePath, intent string) {
	if projectID == "" || memberID == "" {
		fmt.Fprintf(os.Stderr, "team-intent: --team-project-id and --team-member-id are required\n")
		os.Exit(2)
	}
	req := map[string]string{"member_id": memberID, "file_path": filePath, "intent": intent}
	data, _ := json.Marshal(req)
	resp, err := http.Post(serverURL+"/api/v1/projects/"+projectID+"/file-intents", "application/json", strings.NewReader(string(data)))
	if err != nil {
		fmt.Fprintf(os.Stderr, "team-intent: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		fmt.Fprintf(os.Stderr, "team-intent: %s\n", string(body))
		os.Exit(1)
	}
	fmt.Print(string(body))
}

func runTeamDecision(serverURL, projectID, memberID, content string) {
	if projectID == "" || memberID == "" {
		fmt.Fprintf(os.Stderr, "team-decision: --team-project-id and --team-member-id are required\n")
		os.Exit(2)
	}
	req := map[string]string{"content": content, "author_id": memberID}
	data, _ := json.Marshal(req)
	resp, err := http.Post(serverURL+"/api/v1/projects/"+projectID+"/decisions", "application/json", strings.NewReader(string(data)))
	if err != nil {
		fmt.Fprintf(os.Stderr, "team-decision: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		fmt.Fprintf(os.Stderr, "team-decision: %s\n", string(body))
		os.Exit(1)
	}
	fmt.Print(string(body))
}

func runTeamHandoff(serverURL, projectID, memberID, taskID, toID, content string) {
	if projectID == "" || memberID == "" {
		fmt.Fprintf(os.Stderr, "team-handoff: --team-project-id and --team-member-id are required\n")
		os.Exit(2)
	}
	req := map[string]string{"task_id": taskID, "from_id": memberID, "to_id": toID, "content": content}
	data, _ := json.Marshal(req)
	resp, err := http.Post(serverURL+"/api/v1/projects/"+projectID+"/handoffs", "application/json", strings.NewReader(string(data)))
	if err != nil {
		fmt.Fprintf(os.Stderr, "team-handoff: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		fmt.Fprintf(os.Stderr, "team-handoff: %s\n", string(body))
		os.Exit(1)
	}
	fmt.Print(string(body))
}

func runTeamAnnounce(serverURL, projectID, memberID, summary, details string) {
	if projectID == "" || memberID == "" {
		fmt.Fprintf(os.Stderr, "team-announce: --team-project-id and --team-member-id are required\n")
		os.Exit(2)
	}
	req := map[string]string{"member_id": memberID, "summary": summary, "details": details}
	data, _ := json.Marshal(req)
	resp, err := http.Post(serverURL+"/api/v1/projects/"+projectID+"/interface-announce", "application/json", strings.NewReader(string(data)))
	if err != nil {
		fmt.Fprintf(os.Stderr, "team-announce: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		fmt.Fprintf(os.Stderr, "team-announce: %s\n", string(body))
		os.Exit(1)
	}
	fmt.Print(string(body))
}

func runTeamContext(serverURL, projectID string) {
	if projectID == "" {
		fmt.Fprintf(os.Stderr, "team-context: --team-project-id is required\n")
		os.Exit(2)
	}
	resp, err := http.Get(serverURL + "/api/v1/projects/" + projectID + "/decisions")
	if err != nil {
		fmt.Fprintf(os.Stderr, "team-context: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		fmt.Fprintf(os.Stderr, "team-context: %s\n", string(body))
		os.Exit(1)
	}
	var decisions []client.Decision
	if err := json.Unmarshal(body, &decisions); err != nil {
		fmt.Fprintf(os.Stderr, "team-context: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("# Shared Project Decisions")
	fmt.Println("Load these into agent context before starting work:")
	fmt.Println()
	for _, d := range decisions {
		fmt.Printf("- [%s] %s (by %s)\n", d.CreatedAt.Format("2006-01-02 15:04"), d.Content, d.AuthorID)
	}
}

func runTeamWorktrees(serverURL, projectID string) {
	if projectID == "" {
		fmt.Fprintf(os.Stderr, "team-worktrees: --team-project-id is required\n")
		os.Exit(2)
	}
	resp, err := http.Get(serverURL + "/api/v1/projects/" + projectID + "/worktrees")
	if err != nil {
		fmt.Fprintf(os.Stderr, "team-worktrees: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		fmt.Fprintf(os.Stderr, "team-worktrees: %s\n", string(body))
		os.Exit(1)
	}
	var worktrees []server.Worktree
	if err := json.Unmarshal(body, &worktrees); err != nil {
		fmt.Fprintf(os.Stderr, "team-worktrees: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("# Git Worktrees")
	for _, wt := range worktrees {
		fmt.Printf("- %s | task=%s | member=%s | branch=%s | path=%s | status=%s\n",
			shortID(wt.ID), shortID(wt.TaskID), shortID(wt.MemberID), wt.Branch, wt.WorktreePath, wt.Status)
	}
}

func runTeamRoles(serverURL, projectID string) {
	if projectID == "" {
		fmt.Fprintf(os.Stderr, "team-roles: --team-project-id is required\n")
		os.Exit(2)
	}
	resp, err := http.Get(serverURL + "/api/v1/projects/" + projectID + "/members")
	if err != nil {
		fmt.Fprintf(os.Stderr, "team-roles: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		fmt.Fprintf(os.Stderr, "team-roles: %s\n", string(body))
		os.Exit(1)
	}
	var members []server.Member
	if err := json.Unmarshal(body, &members); err != nil {
		fmt.Fprintf(os.Stderr, "team-roles: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("# Project Roles")
	for _, m := range members {
		fmt.Printf("- %s | role=%s | status=%s | joined=%s\n",
			m.MemberID, m.Role, m.Status, m.JoinedAt.Format("2006-01-02 15:04"))
	}
}

func runTeamPendingOps(serverURL, projectID, memberID string) {
	if projectID == "" || memberID == "" {
		fmt.Fprintf(os.Stderr, "team-pending-ops: --team-project-id and --team-member-id are required\n")
		os.Exit(2)
	}
	resp, err := http.Get(serverURL + "/api/v1/projects/" + projectID + "/pending-ops?member_id=" + memberID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "team-pending-ops: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		fmt.Fprintf(os.Stderr, "team-pending-ops: %s\n", string(body))
		os.Exit(1)
	}
	var ops []client.PendingOp
	if err := json.Unmarshal(body, &ops); err != nil {
		fmt.Fprintf(os.Stderr, "team-pending-ops: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("# Pending Operations")
	if len(ops) == 0 {
		fmt.Println("(none)")
		return
	}
	for _, op := range ops {
		fmt.Printf("- %s | type=%s | status=%s | created=%s\n",
			op.ID[:8], op.OpType, op.Status, op.CreatedAt.Format("2006-01-02 15:04"))
	}
}

func runTeamSubmitPendingOp(serverURL, projectID, memberID, opType, opPayload, idempotencyKey string) {
	if projectID == "" || memberID == "" || opType == "" || idempotencyKey == "" {
		fmt.Fprintf(os.Stderr, "team-submit-pending-op: --team-project-id, --team-member-id, --op-type, and --idempotency-key are required\n")
		os.Exit(2)
	}
	req := map[string]string{
		"member_id":      memberID,
		"op_type":        opType,
		"op_payload":     opPayload,
		"idempotency_key": idempotencyKey,
	}
	data, _ := json.Marshal(req)
	resp, err := http.Post(serverURL+"/api/v1/projects/"+projectID+"/pending-ops", "application/json", strings.NewReader(string(data)))
	if err != nil {
		fmt.Fprintf(os.Stderr, "team-submit-pending-op: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		fmt.Fprintf(os.Stderr, "team-submit-pending-op: %s\n", string(body))
		os.Exit(1)
	}
	fmt.Print(string(body))
}

// runTeamWorktreeCreate creates a Git worktree locally and registers it with the server.
func runTeamWorktreeCreate(serverURL, projectID, memberID, taskID, branch, worktreePath string) {
	if projectID == "" || memberID == "" {
		fmt.Fprintf(os.Stderr, "team-worktree-create: --team-project-id and --team-member-id are required\n")
		os.Exit(2)
	}

	// Step 1: Create the Git worktree locally.
	// `git worktree add <path> -b <branch>` creates a new branch and worktree.
	cmd := exec.Command("git", "worktree", "add", worktreePath, "-b", branch)
	out, err := cmd.CombinedOutput()
	if err != nil {
		fmt.Fprintf(os.Stderr, "team-worktree-create: git worktree add failed: %v\noutput: %s\n", err, string(out))
		os.Exit(1)
	}
	fmt.Printf("git worktree created at %s (branch %s)\n", worktreePath, branch)

	// Step 2: Register the worktree with the server.
	req := map[string]string{
		"task_id":       taskID,
		"member_id":     memberID,
		"branch":        branch,
		"worktree_path": worktreePath,
	}
	data, _ := json.Marshal(req)
	resp, err := http.Post(serverURL+"/api/v1/projects/"+projectID+"/worktrees", "application/json", strings.NewReader(string(data)))
	if err != nil {
		fmt.Fprintf(os.Stderr, "team-worktree-create: register worktree: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		fmt.Fprintf(os.Stderr, "team-worktree-create: register worktree: %s\n", string(body))
		os.Exit(1)
	}
	fmt.Print(string(body))
}

// shortID returns the first 8 chars of an ID, or the whole string if shorter.
func shortID(s string) string {
	if len(s) <= 8 {
		return s
	}
	return s[:8]
}

