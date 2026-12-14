package research

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ResearchSource represents a source of research information.
type ResearchSource struct {
	ID       string    `json:"id"`
	Type     string    `json:"type"`     // web, github, doc, api
	URL      string    `json:"url"`
	Title    string    `json:"title"`
	Content  string    `json:"content"`
	FetchedAt time.Time `json:"fetched_at"`
}

// ResearchResult represents the outcome of a research query.
type ResearchResult struct {
	ID          string          `json:"id"`
	Query       string          `json:"query"`
	Sources     []ResearchSource `json:"sources"`
	Summary     string          `json:"summary"`
	KeyFindings []string        `json:"key_findings"`
	CreatedAt   time.Time       `json:"created_at"`
}

// ResearchEngine performs autonomous research on the web and GitHub.
type ResearchEngine struct {
	workingDir string
	mu         sync.Mutex
	results    []*ResearchResult
}

// NewResearchEngine creates a new research engine.
func NewResearchEngine(workingDir string) *ResearchEngine {
	return &ResearchEngine{
		workingDir: workingDir,
		results:    []*ResearchResult{},
	}
}

// ResearchWeb fetches and analyzes web documentation for a given topic.
func (r *ResearchEngine) ResearchWeb(query string, urls []string) (*ResearchResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	result := &ResearchResult{
		ID:        fmt.Sprintf("research-%d", time.Now().UnixNano()),
		Query:     query,
		Sources:   []ResearchSource{},
		CreatedAt: time.Now(),
	}

	for _, u := range urls {
		source, err := fetchWebPage(u)
		if err != nil {
			fmt.Fprintf(os.Stderr, "research: failed to fetch %s: %v\n", u, err)
			continue
		}
		source.Type = "web"
		result.Sources = append(result.Sources, *source)
	}

	result.Summary = summarizeResearch(result.Sources, query)
	result.KeyFindings = extractKeyFindings(result.Sources)

	r.results = append(r.results, result)
	return result, nil
}

// ResearchGitHub clones and analyzes a GitHub repository.
func (r *ResearchEngine) ResearchGitHub(repoURL string) (*ResearchResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Parse repo URL to get owner/repo
	owner, repo, err := parseGitHubURL(repoURL)
	if err != nil {
		return nil, fmt.Errorf("failed to parse GitHub URL: %w", err)
	}

	// Clone to a temp directory
	cloneDir := filepath.Join(r.workingDir, ".ezhilan", "research", "repos", owner+"_"+repo)
	if err := os.MkdirAll(filepath.Dir(cloneDir), 0o755); err != nil {
		return nil, fmt.Errorf("failed to create clone dir: %w", err)
	}

	// Clone the repo (shallow clone for speed)
	cmd := exec.Command("git", "clone", "--depth", "1", repoURL, cloneDir)
	if output, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("failed to clone repo: %w\noutput: %s", err, string(output))
	}

	// Analyze the repo
	analysis := analyzeGitHubRepo(cloneDir)

	result := &ResearchResult{
		ID:        fmt.Sprintf("research-%d", time.Now().UnixNano()),
		Query:     fmt.Sprintf("github:%s/%s", owner, repo),
		Sources:   []ResearchSource{{
			ID:       fmt.Sprintf("github-%s-%s", owner, repo),
			Type:     "github",
			URL:      repoURL,
			Title:    fmt.Sprintf("%s/%s", owner, repo),
			Content:  analysis,
			FetchedAt: time.Now(),
		}},
		Summary:     analysis,
		CreatedAt:   time.Now(),
	}

	r.results = append(r.results, result)
	return result, nil
}

// ResearchDocumentation fetches documentation from a documentation URL.
func (r *ResearchEngine) ResearchDocumentation(docURL string) (*ResearchSource, error) {
	return fetchWebPage(docURL)
}

// fetchWebPage fetches a web page and extracts its text content.
func fetchWebPage(rawURL string) (*ResearchSource, error) {
	req, err := http.NewRequest("GET", rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("User-Agent", "Ezhilan/1.0 (research bot)")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read body: %w", err)
	}

	content := string(body)

	// Extract title from HTML
	title := extractHTMLTitle(content)

	// Strip HTML tags for text content
	textContent := stripHTMLTags(content)

	return &ResearchSource{
		ID:        fmt.Sprintf("web-%d", time.Now().UnixNano()),
		Type:      "web",
		URL:       rawURL,
		Title:     title,
		Content:   textContent,
		FetchedAt: time.Now(),
	}, nil
}

// extractHTMLTitle extracts the title from HTML content.
func extractHTMLTitle(html string) string {
	re := regexp.MustCompile(`(?is)<title>(.*?)</title>`)
	match := re.FindStringSubmatch(html)
	if len(match) > 1 {
		return strings.TrimSpace(match[1])
	}
	return "Untitled"
}

// stripHTMLTags removes HTML tags from content.
func stripHTMLTags(html string) string {
	re := regexp.MustCompile(`<[^>]*>`)
	text := re.ReplaceAllString(html, " ")
	// Collapse whitespace
	re = regexp.MustCompile(`\s+`)
	text = re.ReplaceAllString(text, " ")
	return strings.TrimSpace(text)
}

// summarizeResearch summarizes research sources.
func summarizeResearch(sources []ResearchSource, query string) string {
	if len(sources) == 0 {
		return "No sources found."
	}

	var summary strings.Builder
	summary.WriteString(fmt.Sprintf("Research summary for: %s\n\n", query))

	for i, source := range sources {
		summary.WriteString(fmt.Sprintf("%d. %s (%s)\n", i+1, source.Title, source.URL))
		// Truncate content for summary
		content := source.Content
		if len(content) > 500 {
			content = content[:500] + "..."
		}
		summary.WriteString(fmt.Sprintf("   %s\n\n", content))
	}

	return summary.String()
}

// extractKeyFindings extracts key findings from research sources.
func extractKeyFindings(sources []ResearchSource) []string {
	var findings []string

	for _, source := range sources {
		content := source.Content
		// Look for code blocks, API endpoints, key terms
		// Simple heuristic: look for code blocks and important terms
		codeBlocks := regexp.MustCompile(`(?is)<pre[^>]*>(.*?)</pre>`).FindAllString(content, -1)
		for _, block := range codeBlocks {
			cleaned := stripHTMLTags(block)
			if len(cleaned) > 10 && len(cleaned) < 200 {
				findings = append(findings, cleaned)
			}
		}

		// Look for API endpoints
		apiEndpoints := regexp.MustCompile(`(?:GET|POST|PUT|DELETE|PATCH)\s+/[a-zA-Z0-9_/.-]*`).FindAllString(content, -1)
		for _, endpoint := range apiEndpoints {
			findings = append(findings, "API: "+endpoint)
		}
	}

	// Deduplicate
	seen := make(map[string]bool)
	var unique []string
	for _, f := range findings {
		if !seen[f] {
			seen[f] = true
			unique = append(unique, f)
		}
	}

	if len(unique) == 0 {
		unique = append(unique, "No specific findings extracted from sources")
	}

	return unique
}

// parseGitHubURL parses a GitHub URL to extract owner and repo.
func parseGitHubURL(repoURL string) (string, string, error) {
	// Handle https://github.com/owner/repo
	re := regexp.MustCompile(`github\.com[:/]([^/]+)/([^/]+?)(?:\.git)?$`)
	match := re.FindStringSubmatch(repoURL)
	if len(match) < 3 {
		return "", "", fmt.Errorf("invalid GitHub URL: %s", repoURL)
	}
	return match[1], match[2], nil
}

// analyzeGitHubRepo analyzes a cloned GitHub repository.
func analyzeGitHubRepo(repoDir string) string {
	var analysis strings.Builder

	// List top-level files
	entries, err := os.ReadDir(repoDir)
	if err != nil {
		return fmt.Sprintf("failed to read repo: %v", err)
	}

	analysis.WriteString("Repository structure:\n")
	for _, entry := range entries {
		if entry.IsDir() {
			analysis.WriteString(fmt.Sprintf("  📁 %s/\n", entry.Name()))
		} else {
			analysis.WriteString(fmt.Sprintf("  📄 %s\n", entry.Name()))
		}
	}

	// Look for common files
	commonFiles := []string{"README.md", "README.rst", "README.txt", "package.json", "go.mod", "Cargo.toml", "setup.py", "requirements.txt"}
	for _, f := range commonFiles {
		path := filepath.Join(repoDir, f)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			data, err := os.ReadFile(path)
			if err == nil {
				analysis.WriteString(fmt.Sprintf("\n--- %s ---\n", f))
				content := string(data)
				if len(content) > 2000 {
					content = content[:2000] + "..."
				}
				analysis.WriteString(content)
				analysis.WriteString("\n")
			}
		}
	}

	return analysis.String()
}

// GetResults returns all research results.
func (r *ResearchEngine) GetResults() []*ResearchResult {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := make([]*ResearchResult, len(r.results))
	copy(result, r.results)
	return result
}

// GetResultByID returns a research result by ID.
func (r *ResearchEngine) GetResultByID(id string) (*ResearchResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, result := range r.results {
		if result.ID == id {
			return result, nil
		}
	}
	return nil, fmt.Errorf("research result %s not found", id)
}

// SearchResults searches research results by query.
func (r *ResearchEngine) SearchResults(query string) []*ResearchResult {
	r.mu.Lock()
	defer r.mu.Unlock()

	queryLower := strings.ToLower(query)
	var results []*ResearchResult

	for _, result := range r.results {
		if strings.Contains(strings.ToLower(result.Query), queryLower) {
			results = append(results, result)
		}
		for _, source := range result.Sources {
			if strings.Contains(strings.ToLower(source.Title), queryLower) ||
				strings.Contains(strings.ToLower(source.Content), queryLower) {
				results = append(results, result)
				break
			}
		}
	}

	return results
}
