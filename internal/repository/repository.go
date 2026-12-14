package repository

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// FileInfo represents information about a file in the repository.
type FileInfo struct {
	Path       string   `json:"path"`
	Language   string   `json:"language"`
	Size       int64    `json:"size"`
	Symbols    []Symbol `json:"symbols"`
	Imports    []string `json:"imports"`
	Exports    []string `json:"exports"`
}

// Symbol represents a code symbol (function, class, variable, etc.).
type Symbol struct {
	Name      string   `json:"name"`
	Kind      string   `json:"kind"` // function, class, interface, variable, constant
	Line      int      `json:"line"`
	File      string   `json:"file"`
	Signature string   `json:"signature,omitempty"`
	Calls     []string `json:"calls,omitempty"` // functions this symbol calls
}

// Repository represents an indexed repository.
type Repository struct {
	Path       string            `json:"path"`
	Files      map[string]*FileInfo `json:"files"`
	SymbolIndex map[string][]*Symbol `json:"symbol_index"` // symbol name -> symbols
	ImportGraph  map[string][]string   `json:"import_graph"` // file -> files it imports
	CallGraph    map[string][]string   `json:"call_graph"`   // function -> functions it calls
	mu           sync.RWMutex
}

// NewRepository creates a new empty repository index.
func NewRepository(path string) *Repository {
	return &Repository{
		Path:        path,
		Files:       make(map[string]*FileInfo),
		SymbolIndex: make(map[string][]*Symbol),
		ImportGraph: make(map[string][]string),
		CallGraph:   make(map[string][]string),
	}
}

// Index indexes all files in the repository.
func (r *Repository) Index() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	err := filepath.Walk(r.Path, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}

		// Skip hidden files/dirs and common ignore patterns
		relPath, _ := filepath.Rel(r.Path, path)
		parts := strings.Split(relPath, string(filepath.Separator))
		for _, part := range parts {
			if strings.HasPrefix(part, ".") || part == "node_modules" || part == "vendor" ||
				part == ".git" || part == "__pycache__" || part == ".venv" {
				return nil
			}
		}

		// Only index code files
		if !isCodeFile(path) {
			return nil
		}

		fileInfo, err := indexFile(path, r.Path)
		if err != nil {
			// Skip files that can't be read
			return nil
		}

		r.Files[relPath] = fileInfo
		r.ImportGraph[relPath] = fileInfo.Imports

		// Index symbols
		for _, sym := range fileInfo.Symbols {
			symCopy := sym
			r.SymbolIndex[sym.Name] = append(r.SymbolIndex[sym.Name], &symCopy)
			r.CallGraph[sym.Name] = sym.Calls
		}
		return nil
	})
	if err != nil {
		return err
	}

	return nil
}

// isCodeFile checks if a file is a code file based on extension.
func isCodeFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	codeExts := map[string]bool{
		".go": true, ".py": true, ".js": true, ".ts": true, ".tsx": true,
		".jsx": true, ".java": true, ".cpp": true, ".c": true, ".h": true,
		".hpp": true, ".cs": true, ".rb": true, ".php": true, ".swift": true,
		".kt": true, ".rs": true, ".scala": true, ".r": true, ".m": true,
		".mm": true, ".vue": true, ".svelte": true,
	}
	return codeExts[ext]
}

// indexFile indexes a single file.
func indexFile(path, repoRoot string) (*FileInfo, error) {
	relPath, err := filepath.Rel(repoRoot, path)
	if err != nil {
		return nil, err
	}

	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}

	language := detectLanguage(path)

	fileInfo := &FileInfo{
		Path:    relPath,
		Language: language,
		Size:    info.Size(),
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1024*1024), 10*1024*1024) // 10MB max line
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		// Detect imports based on language
		switch language {
		case "go":
			if importMatch := regexp.MustCompile(`^\s*import\s+"([^"]+)"`).FindStringSubmatch(trimmed); len(importMatch) > 1 {
				fileInfo.Imports = append(fileInfo.Imports, importMatch[1])
			}
		case "python":
			if importMatch := regexp.MustCompile(`^\s*(?:import|from)\s+([\w.]+)`).FindStringSubmatch(trimmed); len(importMatch) > 1 {
				fileInfo.Imports = append(fileInfo.Imports, importMatch[1])
			}
		case "javascript", "typescript":
			if importMatch := regexp.MustCompile(`^\s*import\s+(?:[\w*,\s{}]*\s+from\s+)?["']([^"']+)["']`).FindStringSubmatch(trimmed); len(importMatch) > 1 {
				fileInfo.Imports = append(fileInfo.Imports, importMatch[1])
			}
			if importMatch := regexp.MustCompile(`^\s*const\s+(\w+)\s*=\s*require\(["']([^"']+)["']\)`).FindStringSubmatch(trimmed); len(importMatch) > 1 {
				fileInfo.Imports = append(fileInfo.Imports, importMatch[2])
			}
		case "java":
			if importMatch := regexp.MustCompile(`^\s*import\s+([\w.]+);`).FindStringSubmatch(trimmed); len(importMatch) > 1 {
				fileInfo.Imports = append(fileInfo.Imports, importMatch[1])
			}
		}

		// Detect function/class symbols
		switch language {
		case "go":
			if sym := detectGoSymbol(trimmed, lineNum, relPath); sym != nil {
				fileInfo.Symbols = append(fileInfo.Symbols, *sym)
			}
		case "python":
			if sym := detectPythonSymbol(trimmed, lineNum, relPath); sym != nil {
				fileInfo.Symbols = append(fileInfo.Symbols, *sym)
			}
		case "javascript", "typescript":
			if sym := detectJSSymbol(trimmed, lineNum, relPath); sym != nil {
				fileInfo.Symbols = append(fileInfo.Symbols, *sym)
			}
		case "java":
			if sym := detectJavaSymbol(trimmed, lineNum, relPath); sym != nil {
				fileInfo.Symbols = append(fileInfo.Symbols, *sym)
			}
		}
	}

	return fileInfo, scanner.Err()
}

// detectLanguage detects the programming language from file extension.
func detectLanguage(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".go":
		return "go"
	case ".py":
		return "python"
	case ".js":
		return "javascript"
	case ".ts", ".tsx":
		return "typescript"
	case ".jsx":
		return "javascript"
	case ".java":
		return "java"
	case ".cpp", ".cc", ".cxx":
		return "cpp"
	case ".c":
		return "c"
	case ".h", ".hpp":
		return "c"
	case ".cs":
		return "csharp"
	case ".rb":
		return "ruby"
	case ".php":
		return "php"
	case ".swift":
		return "swift"
	case ".kt":
		return "kotlin"
	case ".rs":
		return "rust"
	case ".scala":
		return "scala"
	case ".r":
		return "r"
	case ".m", ".mm":
		return "objective-c"
	case ".vue":
		return "vue"
	case ".svelte":
		return "svelte"
	default:
		return "unknown"
	}
}

// detectGoSymbol detects Go function/type declarations.
func detectGoSymbol(line string, lineNum int, file string) *Symbol {
	if match := regexp.MustCompile(`^func\s+(?:\(\w+\s+\w+\)\s+)?(\w+)\s*\(`).FindStringSubmatch(line); len(match) > 1 {
		return &Symbol{
			Name:     match[1],
			Kind:     "function",
			Line:     lineNum,
			File:     file,
			Signature: line,
		}
	}
	if match := regexp.MustCompile(`^type\s+(\w+)\s+(?:struct|interface|enum)`).FindStringSubmatch(line); len(match) > 1 {
		return &Symbol{
			Name:     match[1],
			Kind:     "type",
			Line:     lineNum,
			File:     file,
			Signature: line,
		}
	}
	return nil
}

// detectPythonSymbol detects Python function/class definitions.
func detectPythonSymbol(line string, lineNum int, file string) *Symbol {
	if match := regexp.MustCompile(`^def\s+(\w+)\s*\(`).FindStringSubmatch(line); len(match) > 1 {
		return &Symbol{
			Name:     match[1],
			Kind:     "function",
			Line:     lineNum,
			File:     file,
			Signature: line,
		}
	}
	if match := regexp.MustCompile(`^class\s+(\w+)`).FindStringSubmatch(line); len(match) > 1 {
		return &Symbol{
			Name:     match[1],
			Kind:     "class",
			Line:     lineNum,
			File:     file,
			Signature: line,
		}
	}
	return nil
}

// detectJSSymbol detects JavaScript/TypeScript function/class declarations.
func detectJSSymbol(line string, lineNum int, file string) *Symbol {
	if match := regexp.MustCompile(`^(?:export\s+)?(?:async\s+)?function\s+(\w+)\s*\(`).FindStringSubmatch(line); len(match) > 1 {
		return &Symbol{
			Name:     match[1],
			Kind:     "function",
			Line:     lineNum,
			File:     file,
			Signature: line,
		}
	}
	if match := regexp.MustCompile(`^(?:export\s+)?class\s+(\w+)`).FindStringSubmatch(line); len(match) > 1 {
		return &Symbol{
			Name:     match[1],
			Kind:     "class",
			Line:     lineNum,
			File:     file,
			Signature: line,
		}
	}
	if match := regexp.MustCompile(`^(?:export\s+)?(?:const|let|var)\s+(\w+)\s*=\s*(?:async\s*)?\([^)]*\)\s*=>`).FindStringSubmatch(line); len(match) > 1 {
		return &Symbol{
			Name:     match[1],
			Kind:     "function",
			Line:     lineNum,
			File:     file,
			Signature: line,
		}
	}
	return nil
}

// detectJavaSymbol detects Java method/class declarations.
func detectJavaSymbol(line string, lineNum int, file string) *Symbol {
	if match := regexp.MustCompile(`^(?:public|private|protected|static|\s)*[\w<>\[\]?,\s]+\s+(\w+)\s*\([^)]*\)\s*\{?$`).FindStringSubmatch(line); len(match) > 1 {
		return &Symbol{
			Name:     match[1],
			Kind:     "method",
			Line:     lineNum,
			File:     file,
			Signature: line,
		}
	}
	if match := regexp.MustCompile(`^(?:public|private|protected)?\s*class\s+(\w+)`).FindStringSubmatch(line); len(match) > 1 {
		return &Symbol{
			Name:     match[1],
			Kind:     "class",
			Line:     lineNum,
			File:     file,
			Signature: line,
		}
	}
	return nil
}

// SearchSymbols searches for symbols matching a query.
func (r *Repository) SearchSymbols(query string) []*Symbol {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var results []*Symbol
	queryLower := strings.ToLower(query)
	for name, symbols := range r.SymbolIndex {
		if strings.Contains(strings.ToLower(name), queryLower) {
			results = append(results, symbols...)
		}
	}

	// Sort by relevance (exact matches first)
	sort.Slice(results, func(i, j int) bool {
		if strings.EqualFold(results[i].Name, query) && !strings.EqualFold(results[j].Name, query) {
			return true
		}
		if strings.HasPrefix(strings.ToLower(results[i].Name), strings.ToLower(query)) &&
			!strings.HasPrefix(strings.ToLower(results[j].Name), strings.ToLower(query)) {
			return true
		}
		return results[i].Line < results[j].Line
	})

	return results
}

// GetFile returns file information by path.
func (r *Repository) GetFile(path string) *FileInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.Files[path]
}

// GetCallers returns functions that call the given function.
func (r *Repository) GetCallers(funcName string) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var callers []string
	for caller, calls := range r.CallGraph {
		for _, call := range calls {
			if call == funcName {
				callers = append(callers, caller)
			}
		}
	}
	return callers
}

// GetFileStats returns statistics about the repository.
func (r *Repository) GetFileStats() map[string]int {
	r.mu.RLock()
	defer r.mu.RUnlock()

	stats := make(map[string]int)
	for _, file := range r.Files {
		stats[file.Language]++
	}
	return stats
}

var _ = fmt.Sprintf
