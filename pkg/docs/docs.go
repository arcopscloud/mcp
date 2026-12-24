package docs

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	defaultCacheTTL = 10 * time.Minute
	maxDocBytes     = 64 * 1024
)

// TopicFiles maps each allowed topic to its live path on arcopscloud.in.
var TopicFiles = map[string]string{
	"llms":       "/llms.txt",
	"docs":       "/docs.md",
	"arcauth":    "/arcauth-docs.md",
	"dbmux":      "/dbmux-docs.md",
	"buckstream": "/buckstream-docs.md",
	"frontedge":  "/frontedge-docs.md",
	"paperplane": "/paperplane-docs.md",
	"ts":         "/ts-docs.md",
	"python":     "/python-docs.md",
	"go":         "/go-docs.md",
	"java":       "/java-docs.md",
}

type cachedDoc struct {
	content   string
	url       string
	expiresAt time.Time
}

// Fetcher fetches and caches live ArcOps markdown docs from DOCS_BASE_URL.
type Fetcher struct {
	baseURL  string
	ttl      time.Duration
	http     *http.Client
	mu       sync.RWMutex
	cache    map[string]cachedDoc
}

// NewFetcher creates a live docs fetcher targeting baseURL (default https://arcopscloud.in).
func NewFetcher(baseURL string) *Fetcher {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = "https://arcopscloud.in"
	}
	return &Fetcher{
		baseURL: baseURL,
		ttl:     defaultCacheTTL,
		http:    &http.Client{Timeout: 10 * time.Second},
		cache:   make(map[string]cachedDoc),
	}
}

// ValidTopics returns the sorted list of supported doc topics.
func ValidTopics() []string {
	out := make([]string, 0, len(TopicFiles))
	for k := range TopicFiles {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Get fetches the markdown content and exact URL for topic.
func (f *Fetcher) Get(ctx context.Context, topic string) (content string, sourceURL string, err error) {
	key := strings.ToLower(strings.TrimSpace(topic))
	if key == "" {
		key = "docs"
	}
	relPath, ok := TopicFiles[key]
	if !ok {
		return "", "", fmt.Errorf("unknown docs topic %q; valid topics: %s", topic, strings.Join(ValidTopics(), ", "))
	}

	now := time.Now()
	f.mu.RLock()
	if entry, found := f.cache[key]; found && now.Before(entry.expiresAt) {
		f.mu.RUnlock()
		return entry.content, entry.url, nil
	}
	f.mu.RUnlock()

	targetURL := f.baseURL + relPath
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", targetURL, fmt.Errorf("build docs request: %w", err)
	}
	resp, err := f.http.Do(req)
	if err != nil {
		return "", targetURL, fmt.Errorf("fetch docs %s: %w", targetURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", targetURL, fmt.Errorf("docs %s returned HTTP %d", targetURL, resp.StatusCode)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxDocBytes))
	if err != nil {
		return "", targetURL, fmt.Errorf("read docs %s: %w", targetURL, err)
	}
	body := string(raw)

	f.mu.Lock()
	f.cache[key] = cachedDoc{
		content:   body,
		url:       targetURL,
		expiresAt: time.Now().Add(f.ttl),
	}
	f.mu.Unlock()

	return body, targetURL, nil
}

