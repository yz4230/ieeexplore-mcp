package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/yz4230/ieeexplore-mcp/ieeexplore"
)

type searchInput struct {
	Query           string `json:"query" jsonschema:"IEEE Xplore search terms, usually 2-6 technical keywords. Words are ANDed; OR, NOT, parentheses and quoted phrases are supported"`
	Page            int    `json:"page,omitempty" jsonschema:"Pagination page number, starting at 1"`
	ArticlesPerPage int    `json:"articlesPerPage,omitempty" jsonschema:"How many articles to return per page, default 25"`
}

type searchResultEntry struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Authors     []string `json:"authors"`
	Publication string   `json:"publication"`
	Year        string   `json:"year"`
	DOI         string   `json:"doi"`
	Abstract    string   `json:"abstract"`
}

type searchResult struct {
	CurrentPage   int                 `json:"current_page"`
	TotalPages    int                 `json:"total_pages"`
	TotalArticles int                 `json:"total_articles"`
	Articles      []searchResultEntry `json:"articles"`
}

type getArticleInput struct {
	ID string `json:"id" jsonschema:"IEEE Xplore document number from search results, not a DOI"`
}

const (
	searchToolDescription = "Search IEEE Xplore for papers and return concise metadata. " +
		"Use this first for discovery, related-work lookups, and title matching. " +
		"Keep queries short and technical, usually 2-6 essential keywords rather than full natural-language questions. " +
		"Space-separated words are combined with AND, so every word must match: drop words if there are too few results. " +
		"Also supported: OR, NOT, parentheses (always group OR, e.g. SRv6 AND (eBPF OR XDP)), " +
		"\"exact phrase\", trailing wildcard (rout*), and title-only search (\"Document Title\":SRv6). " +
		"If the user knows only a title or topic, search first to identify the IEEE document number. " +
		"Use get_article with a returned id when you need the abstract, metadata, or available article page content."
	getArticleToolDescription = "Fetch metadata and available article page content as Markdown for an IEEE Xplore document number. " +
		"Use the id returned by search, not a DOI. " +
		"Prefer this after search when the user wants to read or summarize a specific paper."
	serverInstructions = "Use search for paper discovery and get_article for full article details.\n" +
		"Search queries should be short, technical keyword phrases rather than long questions.\n" +
		"When a user provides only a title or topic, search first to resolve the IEEE document number.\n" +
		"The get_article id is the IEEE document/article number returned by search, not a DOI.\n" +
		"When summarizing results, preserve the article id, DOI, publication, and year."
)

// textResult returns text as the only content of a tool result. The tools have
// output type any, so the SDK declares no output schema and does not send the
// same data again as structuredContent.
func textResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

// formatArticle renders an article as Markdown: metadata, abstract, then the
// article body, whose own headings start at level 2.
func formatArticle(a *ieeexplore.Article) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", a.Title)
	for _, field := range []struct{ name, value string }{
		{"ID", a.ID},
		{"Authors", strings.Join(a.Authors, ", ")},
		{"Publication", a.Publication},
		{"Year", a.Year},
		{"DOI", a.DOI},
	} {
		if field.value != "" {
			fmt.Fprintf(&b, "- %s: %s\n", field.name, field.value)
		}
	}
	if a.Abstract != "" {
		fmt.Fprintf(&b, "\n## Abstract\n\n%s\n", a.Abstract)
	}
	if a.Content != "" {
		fmt.Fprintf(&b, "\n%s\n", a.Content)
	}
	return b.String()
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
	server := mcp.NewServer(&mcp.Implementation{
		Name:    "ieeexplore-search",
		Title:   "IEEE Xplore Search MCP",
		Version: "0.1",
	}, &mcp.ServerOptions{
		Instructions: serverInstructions,
		Logger:       logger,
	})

	server.AddReceivingMiddleware(func(mh mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (result mcp.Result, err error) {
			if ctr, ok := req.(*mcp.CallToolRequest); ok {
				logger.Info("Tool called", "method", ctr.Params.Name, "input", string(ctr.Params.Arguments))
			}
			return mh(ctx, method, req)
		}
	})

	client := ieeexplore.NewClient()

	mcp.AddTool(server, &mcp.Tool{
		Name:        "search",
		Title:       "IEEE Xplore Search",
		Description: searchToolDescription,
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:    true,
			DestructiveHint: new(false),
		},
	}, func(ctx context.Context, req *mcp.CallToolRequest, input searchInput) (*mcp.CallToolResult, any, error) {
		if input.Page == 0 {
			input.Page = 1
		}
		if input.ArticlesPerPage == 0 {
			input.ArticlesPerPage = ieeexplore.DefaultArticlesPerPage
		}
		result, err := client.Search(input.Query, input.Page, input.ArticlesPerPage)
		if err != nil {
			return nil, nil, err
		}
		var res searchResult
		res.Articles = make([]searchResultEntry, 0, len(result.Records))
		res.CurrentPage = input.Page
		res.TotalPages = result.TotalPages
		res.TotalArticles = result.TotalRecords
		for _, record := range result.Records {
			authors := make([]string, 0, len(record.Authors))
			for _, author := range record.Authors {
				authors = append(authors, author.PreferredName)
			}
			entry := searchResultEntry{
				ID:          record.ArticleNumber,
				Title:       record.ArticleTitle,
				Authors:     authors,
				Publication: record.PublicationTitle,
				Year:        record.PublicationYear,
				DOI:         record.DOI,
				Abstract:    record.Abstract,
			}
			res.Articles = append(res.Articles, entry)
		}

		text, err := json.Marshal(res)
		if err != nil {
			return nil, nil, fmt.Errorf("encode search result: %w", err)
		}
		return textResult(string(text)), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_article",
		Title:       "Get IEEE Xplore Article",
		Description: getArticleToolDescription,
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:    true,
			DestructiveHint: new(false),
		},
	}, func(ctx context.Context, req *mcp.CallToolRequest, input getArticleInput) (*mcp.CallToolResult, any, error) {
		article, err := client.GetArticle(input.ID)
		if err != nil {
			return nil, nil, err
		}
		return textResult(formatArticle(article)), nil, nil
	})

	addr := ":8080"
	port := os.Getenv("PORT")
	if port != "" {
		addr = fmt.Sprintf(":%s", port)
	}

	logger.Info("Starting server", "addr", addr)

	// Stateless is required to negotiate protocol 2026-07-28, which
	// clients such as ChatGPT use exclusively. No tool relies on a session.
	handler, err := withAuth(mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{Stateless: true}))
	if err != nil {
		log.Fatal(err)
	}
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatal(err)
	}
}
