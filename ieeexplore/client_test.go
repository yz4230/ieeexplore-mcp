package ieeexplore

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func TestArticleMarkdown(t *testing.T) {
	const page = `<div class="section"><div class="header article-hdr"><div class="kicker">
			SECTION I.</div><h2>Introduction</h2></div>
<p>See <a ref-type="fig" anchor="fig1" class="fulltext-link">fig. <i>1</i></a> and
<a ref-type="bibr" href="javascript:void()">&lt;b&gt;</a> or <a href="https://example.com/">the site</a>.
<div class="figure figure-full" id="fig1"><div class="img-wrap"><a href="/large.gif"><img src="/small.gif" alt="Fig. 1. - Alt"/></a><div class="zoom-container"><button class="zoom"/></div></div><div class="figcaption"><b class="title">Fig. 1. </b><fig><p>Caption</p></fig></div><p class="links"><button class="all">Show All</button></p></div>
</p><p>Where <disp-formula class="display-formula"><tex-math>x = 1</tex-math><span class="formula"><span class="link">View Source</span><span class="tex">x = 1</span></span></disp-formula> holds.</p></div>
<div class="section"><div class="header article-hdr"><h2>Appendix A</h2></div><p>End.</p></div>`
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(page))
	if err != nil {
		t.Fatal(err)
	}
	got, err := articleMarkdown(doc)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		"## SECTION I. Introduction", "fig. *1*", "[the site](https://example.com/)",
		"**Fig. 1.**", "Caption", "holds.", "## Appendix A", "End.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"Show All", ".gif", "Alt", "View Source", "]()", "javascript:"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("unexpected %q in:\n%s", unwanted, got)
		}
	}
	if n := strings.Count(got, "x = 1"); n != 1 {
		t.Errorf("formula appears %d times, want 1:\n%s", n, got)
	}
}
