package orm

import (
	"net/url"
	"strconv"
)

// Paginator holds a page of records and its metadata.
type Paginator struct {
	Items       Records
	Total       int64
	PerPage     int
	CurrentPage int
	Path        string
	Query       url.Values
}

// LastPage returns the final page number.
func (p *Paginator) LastPage() int {
	if p.PerPage <= 0 {
		return 1
	}
	pages := int((p.Total + int64(p.PerPage) - 1) / int64(p.PerPage))
	if pages < 1 {
		return 1
	}
	return pages
}

// HasPages reports whether more than one page exists.
func (p *Paginator) HasPages() bool { return p.LastPage() > 1 }

// HasMorePages reports whether a next page exists.
func (p *Paginator) HasMorePages() bool { return p.CurrentPage < p.LastPage() }

// OnFirstPage reports whether this is the first page.
func (p *Paginator) OnFirstPage() bool { return p.CurrentPage <= 1 }

// From returns the first item number on the page.
func (p *Paginator) From() int {
	if len(p.Items) == 0 {
		return 0
	}
	return (p.CurrentPage-1)*p.PerPage + 1
}

// To returns the last item number on the page.
func (p *Paginator) To() int {
	if len(p.Items) == 0 {
		return 0
	}
	return p.From() + len(p.Items) - 1
}

// URL builds the URL for a page.
func (p *Paginator) URL(page int) string {
	path := p.Path
	if path == "" {
		path = "/"
	}
	query := url.Values{}
	for key, values := range p.Query {
		query[key] = append([]string{}, values...)
	}
	if page <= 1 {
		query.Del("page")
	} else {
		query.Set("page", strconv.Itoa(page))
	}
	if encoded := query.Encode(); encoded != "" {
		return path + "?" + encoded
	}
	return path
}

// Link is a single pagination link.
type Link struct {
	URL    string `json:"url"`
	Label  string `json:"label"`
	Page   int    `json:"page"`
	Active bool   `json:"active"`
}

// Links returns the standard previous / numbered / next link set.
func (p *Paginator) Links() []Link {
	links := []Link{}
	previous := p.CurrentPage - 1
	if previous < 1 {
		previous = 1
	}
	links = append(links, Link{URL: p.URL(previous), Label: "Previous", Page: previous})
	last := p.LastPage()
	start := p.CurrentPage - 2
	if start < 1 {
		start = 1
	}
	end := start + 4
	if end > last {
		end = last
	}
	for page := start; page <= end; page++ {
		links = append(links, Link{URL: p.URL(page), Label: strconv.Itoa(page), Page: page, Active: page == p.CurrentPage})
	}
	next := p.CurrentPage + 1
	if next > last {
		next = last
	}
	links = append(links, Link{URL: p.URL(next), Label: "Next", Page: next})
	return links
}

// ToMap renders pagination metadata for JSON resources.
func (p *Paginator) ToMap(items []map[string]any) map[string]any {
	return map[string]any{
		"data": items,
		"meta": map[string]any{
			"current_page": p.CurrentPage,
			"last_page":    p.LastPage(),
			"per_page":     p.PerPage,
			"total":        p.Total,
			"from":         p.From(),
			"to":           p.To(),
		},
		"links": p.Links(),
	}
}
