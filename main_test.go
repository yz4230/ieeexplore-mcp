package main

import (
	"testing"

	"github.com/yz4230/ieeexplore-mcp/ieeexplore"
)

func TestFormatArticle(t *testing.T) {
	full := &ieeexplore.Article{
		ID: "123", Title: "A Title", Authors: []string{"A. One", "B. Two"},
		Publication: "A Journal", Year: "2024", DOI: "10.1109/x",
		Abstract: "Short.", Content: "## Introduction\n\nBody.",
	}
	want := "# A Title\n\n- ID: 123\n- Authors: A. One, B. Two\n- Publication: A Journal\n- Year: 2024\n- DOI: 10.1109/x\n" +
		"\n## Abstract\n\nShort.\n\n## Introduction\n\nBody.\n"
	if got := formatArticle(full); got != want {
		t.Errorf("full article:\n%q\nwant\n%q", got, want)
	}

	bare := &ieeexplore.Article{ID: "123", Title: "A Title"}
	if got, want := formatArticle(bare), "# A Title\n\n- ID: 123\n"; got != want {
		t.Errorf("article without optional fields:\n%q\nwant\n%q", got, want)
	}
}
