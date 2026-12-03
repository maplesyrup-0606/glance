package glance

import (
	"context"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"
)

var repositoriesWidgetTemplate = mustParseTemplate("repositories.html", "widget-base.html")

type repositoriesWidget struct {
	widgetBase    `yaml:",inline"`
	Repositories  []string            `yaml:"repositories"`
	Token         string              `yaml:"token"`
	SortBy        string              `yaml:"sort-by"`
	CollapseAfter int                 `yaml:"collapse-after"`
	Repos         []repositorySummary `yaml:"-"`
}

func (widget *repositoriesWidget) initialize() error {
	widget.withTitle("Repositories").withCacheDuration(30 * time.Minute)

	if widget.CollapseAfter == 0 || widget.CollapseAfter < -1 {
		widget.CollapseAfter = 5
	}

	switch widget.SortBy {
	case "", "none", "updated", "stars":
	default:
		return fmt.Errorf("invalid sort-by value %q, must be one of: none, updated, stars", widget.SortBy)
	}

	if len(widget.Repositories) == 0 {
		return fmt.Errorf("no repositories specified")
	}

	for i := range widget.Repositories {
		name, err := normalizeGithubRepositoryName(widget.Repositories[i])
		if err != nil {
			return err
		}

		widget.Repositories[i] = name
	}

	return nil
}

func (widget *repositoriesWidget) update(ctx context.Context) {
	repos, err := fetchRepositorySummariesFromGithub(widget.Repositories, widget.Token)

	if !widget.canContinueUpdateAfterHandlingErr(err) {
		return
	}

	switch widget.SortBy {
	case "updated":
		sort.SliceStable(repos, func(i, j int) bool {
			return repos[i].PushedAt.After(repos[j].PushedAt)
		})
	case "stars":
		sort.SliceStable(repos, func(i, j int) bool {
			return repos[i].Stars > repos[j].Stars
		})
	}

	widget.Repos = repos
}

func (widget *repositoriesWidget) Render() template.HTML {
	return widget.renderTemplate(widget, repositoriesWidgetTemplate)
}

// Accepts "owner/repo" as well as full URLs such as "https://github.com/owner/repo"
// so that links can be pasted straight from the browser
func normalizeGithubRepositoryName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	name = strings.TrimPrefix(name, "https://")
	name = strings.TrimPrefix(name, "http://")
	name = strings.TrimPrefix(name, "www.")
	name = strings.TrimPrefix(name, "github.com/")
	name = strings.TrimSuffix(name, "/")
	name = strings.TrimSuffix(name, ".git")

	parts := strings.Split(name, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", fmt.Errorf("invalid repository %q, expected owner/repo or a github.com URL", raw)
	}

	return name, nil
}

type repositorySummary struct {
	Name        string
	Description string
	Language    string
	Stars       int
	OpenIssues  int
	IsArchived  bool
	PushedAt    time.Time
}

type githubRepositorySummaryResponseJson struct {
	Name        string `json:"full_name"`
	Description string `json:"description"`
	Language    string `json:"language"`
	Stars       int    `json:"stargazers_count"`
	OpenIssues  int    `json:"open_issues_count"`
	Archived    bool   `json:"archived"`
	PushedAt    string `json:"pushed_at"`
}

func fetchRepositorySummariesFromGithub(repos []string, token string) ([]repositorySummary, error) {
	requests := make([]*http.Request, len(repos))

	for i := range repos {
		request, _ := http.NewRequest("GET", fmt.Sprintf("https://api.github.com/repos/%s", repos[i]), nil)

		if token != "" {
			request.Header.Add("Authorization", "Bearer "+token)
		}

		requests[i] = request
	}

	job := newJob(decodeJsonFromRequestTask[githubRepositorySummaryResponseJson](defaultHTTPClient), requests)
	responses, errs, err := workerPoolDo(job)
	if err != nil {
		return nil, err
	}

	summaries := make([]repositorySummary, 0, len(responses))
	var failed int

	for i := range responses {
		if errs[i] != nil {
			failed++
			slog.Error("Failed to fetch repository", "repository", repos[i], "error", errs[i])
			continue
		}

		r := responses[i]
		summaries = append(summaries, repositorySummary{
			Name:        r.Name,
			Description: r.Description,
			Language:    r.Language,
			Stars:       r.Stars,
			OpenIssues:  r.OpenIssues,
			IsArchived:  r.Archived,
			PushedAt:    parseRFC3339Time(r.PushedAt),
		})
	}

	if len(summaries) == 0 {
		return nil, errNoContent
	}

	if failed > 0 {
		return summaries, fmt.Errorf("%w: could not get %d repositories", errPartialContent, failed)
	}

	return summaries, nil
}
