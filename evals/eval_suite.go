package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io/ioutil"
	"os"
	"path/filepath"
	"strings"

	"ezhilan/internal/evalrunner"
	"ezhilan/internal/providers"
	"ezhilan/internal/shell"
)

var (
	apiKey      = flag.String("api-key", os.Getenv("OPENAI_API_KEY"), "LLM API key (or OPENAI_API_KEY env var)")
	anthropicKey = flag.String("anthropic-key", os.Getenv("ANTHROPIC_API_KEY"), "Anthropic API key (or ANTHROPIC_API_KEY env var)")
	baseURL     = flag.String("base-url", os.Getenv("NIM_BASE_URL"), "OpenAI-compatible base URL (or NIM_BASE_URL env var), e.g. https://integrate.api.nvidia.com/v1")
	model       = flag.String("model", os.Getenv("EZHILAN_EVAL_MODEL"), "Model name (or EZHILAN_EVAL_MODEL env var)")
	maxIters    = flag.Int("max-iters", 10, "Max iterations per task")
	maxTokens   = flag.Int("max-tokens", 4000, "Max tokens per LLM response")
	temperature = flag.Float64("temperature", 0.2, "LLM temperature")
	outFile     = flag.String("out", "evals/results/eval_results.json", "Output JSON file path")
	tasksDir    = flag.String("tasks-dir", "evals/tasks", "Path to tasks directory")
)

func main() {
	flag.Parse()

	if *apiKey == "" && *anthropicKey == "" {
		fmt.Fprintf(os.Stderr, "Error: API key required. Set OPENAI_API_KEY or ANTHROPIC_API_KEY env var\n")
		os.Exit(1)
	}
	if *model == "" {
		*model = "gpt-4"
		fmt.Fprintf(os.Stderr, "Warning: no model specified, defaulting to %s\n", *model)
	}

	// Create provider based on available keys or model name.
	var prov providers.Provider
	var err error
	if *anthropicKey != "" || strings.HasPrefix(*model, "claude") {
		prov = providers.NewAnthropic(*anthropicKey)
	} else {
		prov = providers.NewOpenAI(*baseURL, *apiKey)
	}

	cfg := evalrunner.Config{
		Provider:    prov,
		Model:       *model,
		Temperature: *temperature,
		MaxTokens:   *maxTokens,
		MaxIters:    *maxIters,
	}

	shellMgr := shell.NewManager()
	runner := evalrunner.NewRunner(cfg, shellMgr)
	defer shellMgr.Close()

	tasks := loadTasks(*tasksDir)

	suite := evalrunner.SuiteResult{}
	for _, t := range tasks {
		fmt.Printf("\n=== Running %s: %s ===\n", t.ID, t.Name)
		result, err := runner.RunTask(context.Background(), t.ID, t.Name, t.Dir, t.Prompt)
		if err != nil {
			fmt.Fprintf(os.Stderr, "  ERROR: %v\n", err)
			result = &evalrunner.Result{
				TaskID:        t.ID,
				TaskName:      t.Name,
				Passed:        false,
				FailureReason: fmt.Sprintf("runner error: %v", err),
			}
		}
		status := "PASS"
		if !result.Passed {
			status = "FAIL"
		}
		fmt.Printf("  [%s] iters=%d tokens=%d cost=%.4f dur=%.2fs", status, result.Iterations, result.InputTokens+result.OutputTokens, result.CostUSD, result.DurationSec)
		if result.FailureReason != "" {
			fmt.Printf(" reason=%s", result.FailureReason)
		}
		fmt.Println()

		suite.TotalTasks++
		suite.Results = append(suite.Results, *result)
		if result.Passed {
			suite.PassedTasks++
		} else {
			suite.FailedTasks++
		}
		suite.TotalIters += result.Iterations
		suite.TotalTokens += result.InputTokens + result.OutputTokens
		suite.TotalCost += result.CostUSD
		suite.TotalDuration += result.DurationSec
	}

	// Print summary table.
	fmt.Println("\n========================================")
	fmt.Println(" EVAL SUITE SUMMARY")
	fmt.Println("========================================")
	fmt.Printf("%-25s %-8s %-10s %-10s %-10s %-10s\n", "TASK", "STATUS", "ITERS", "TOKENS", "COST($)", "DURATION(s)")
	fmt.Println("----------------------------------------")
	for _, r := range suite.Results {
		status := "PASS"
		if !r.Passed {
			status = "FAIL"
		}
		fmt.Printf("%-25s %-8s %-10d %-10d %-10.4f %-10.2f\n", r.TaskName, status, r.Iterations, r.InputTokens+r.OutputTokens, r.CostUSD, r.DurationSec)
	}
	fmt.Println("----------------------------------------")
	fmt.Printf("%-25s %-8s %-10d %-10d %-10.4f %-10.2f\n", "TOTAL", fmt.Sprintf("%d/%d", suite.PassedTasks, suite.TotalTasks), suite.TotalIters, suite.TotalTokens, suite.TotalCost, suite.TotalDuration)

	// Write JSON results.
	if err := os.MkdirAll(filepath.Dir(*outFile), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating results dir: %v\n", err)
		os.Exit(1)
	}
	data, err := json.MarshalIndent(suite, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error marshaling results: %v\n", err)
		os.Exit(1)
	}
	if err := ioutil.WriteFile(*outFile, data, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "Error writing results: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("\nResults written to %s\n", *outFile)

	if suite.FailedTasks > 0 {
		os.Exit(1)
	}
}