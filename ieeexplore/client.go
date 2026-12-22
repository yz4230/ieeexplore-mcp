package ieeexplore

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"strconv"
	"strings"

	htmltomarkdown "github.com/JohannesKaufmann/html-to-markdown/v2"
	"github.com/PuerkitoBio/goquery"
)

type Client struct {
	http *http.Client
}

const DefaultArticlesPerPage = 25

func NewClient() *Client {
	return &Client{
		http: http.DefaultClient,
	}
}

type searchParams struct {
	NewSearch    bool     `json:"newsearch"`
	QueryText    string   `json:"queryText"`
	Highlight    bool     `json:"highlight"`
	ReturnFacets []string `json:"returnFacets"`
	ReturnType   string   `json:"returnType"`
	MatchPubs    bool     `json:"matchPubs"`
	RowsPerPage  int      `json:"rowsPerPage"`
	PageNumber   *string  `json:"pageNumber,omitempty"`
}

func (c *Client) Search(query string, page int, articlesPerPage int) (*SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("query must not be empty")
	}
	if articlesPerPage == 0 {
		articlesPerPage = DefaultArticlesPerPage
	}

	params := searchParams{
		NewSearch:    true,
		QueryText:    query,
		Highlight:    false,
		ReturnFacets: []string{"ALL"},
		ReturnType:   "SEARCH",
		MatchPubs:    true,
		RowsPerPage:  articlesPerPage,
	}
	if page > 1 {
		params.PageNumber = new(strconv.Itoa(page))
	}

	payload, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, "https://ieeexplore.ieee.org/rest/search", bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	setSearchHeaders(req)
	req.Header.Set("content-type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("search IEEE Xplore: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("IEEE Xplore returned %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}

	var result SearchResult
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	return &result, nil
}

type Article struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Authors     []string `json:"authors"`
	Publication string   `json:"publication"`
	Year        string   `json:"year"`
	DOI         string   `json:"doi"`
	Abstract    string   `json:"abstract"`
	Content     string   `json:"content"`
}

func (c *Client) GetArticle(id string) (*Article, error) {
	metadata, err := c.fetchArticleMetadata(id)
	if err != nil {
		return nil, err
	}

	authors := make([]string, 0, len(metadata.Authors))
	for _, author := range metadata.Authors {
		authors = append(authors, author.Name)
	}

	content, err := c.fetchArticleContent(id)
	if err != nil {
		return nil, fmt.Errorf("fetch article content: %w", err)
	}

	return &Article{
		ID:          id,
		Title:       metadata.Title,
		Authors:     authors,
		Publication: metadata.PublicationTitle,
		Year:        metadata.PublicationYear,
		DOI:         metadata.DOI,
		Abstract:    metadata.Abstract,
		Content:     content,
	}, nil
}

// fetchArticleMetadata reads document metadata from the REST endpoint.
// The public /document/{id} page sits behind an AWS WAF challenge that answers
// HTTP 202 with an empty body, so it cannot be scraped for xplGlobal metadata.
func (c *Client) fetchArticleMetadata(id string) (*XPLGlobal, error) {
	endpoint := fmt.Sprintf("https://ieeexplore.ieee.org/rest/document/%s/abstract", id)

	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	setSearchHeaders(req)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch article metadata: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("IEEE Xplore returned %s for document %s", resp.Status, id)
	}

	var metadata XPLGlobal
	if err := json.NewDecoder(resp.Body).Decode(&metadata); err != nil {
		return nil, fmt.Errorf("decode metadata JSON: %w", err)
	}
	if metadata.Title == "" {
		return nil, fmt.Errorf("metadata not found for document %s", id)
	}
	return &metadata, nil
}

func (c *Client) fetchArticleContent(id string) (string, error) {
	endpoint := fmt.Sprintf("https://ieeexplore.ieee.org/rest/document/%s", id)
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}
	setSearchHeaders(req)

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch article content: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("IEEE Xplore returned %s for document %s content", resp.Status, id)
	}

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return "", fmt.Errorf("parse article content: %w", err)
	}

	return articleMarkdown(doc)
}

// articleMarkdown converts an article body to Markdown, dropping the parts of
// the page that only make sense in the IEEE Xplore UI.
func articleMarkdown(doc *goquery.Document) (string, error) {
	// Figure and table images answer 403 outside the site, so keep only their
	// captions. The .formula block repeats the LaTeX next to it for the viewer.
	doc.Find(".figure .img-wrap, .figure .links, .display-formula .formula").Remove()

	// Citations and cross-references have no usable target; keep their text.
	doc.Find("a[ref-type]").Each(func(_ int, s *goquery.Selection) {
		s.ReplaceWithSelection(s.Contents())
	})

	// "SECTION I." sits in its own element above the heading. Move it into the
	// heading, because the text refers to sections by number.
	doc.Find(".article-hdr .kicker").Each(func(_ int, s *goquery.Selection) {
		number := strings.TrimSpace(s.Text())
		if heading := s.SiblingsFiltered("h2"); number != "" && heading.Length() > 0 {
			heading.PrependHtml(html.EscapeString(number) + " ")
			s.Remove()
		}
	})

	body, err := doc.Html()
	if err != nil {
		return "", fmt.Errorf("get article content HTML: %w", err)
	}

	markdown, err := htmltomarkdown.ConvertString(body)
	if err != nil {
		return "", fmt.Errorf("convert HTML to markdown: %w", err)
	}

	return markdown, nil
}

func setSearchHeaders(req *http.Request) {
	req.Header.Set("accept", "application/json, text/plain, */*")
	req.Header.Set("accept-language", "en-US,en;q=0.9,ja;q=0.8")
	req.Header.Set("cache-control", "no-cache")
	req.Header.Set("origin", "https://ieeexplore.ieee.org")
	req.Header.Set("pragma", "no-cache")
	req.Header.Set("referer", "https://ieeexplore.ieee.org")
	req.Header.Set("user-agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/147.0.0.0 Safari/537.36")
	req.Header.Set("x-security-request", "required")
}
