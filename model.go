package main

type review struct {
	Snapshot string    `json:"snapshot"`
	Base     string    `json:"base"`
	Head     string    `json:"head"`
	Files    []*file   `json:"files"`
	Features []feature `json:"features"`
	Edges    []edge    `json:"edges"`
	Dirty    bool      `json:"dirty"`
	Demo     bool      `json:"demo,omitempty"`
}

type file struct {
	ID      string   `json:"id"`
	Path    string   `json:"path"`
	Depth   int      `json:"depth"`
	Hunks   []*hunk  `json:"hunks"`
	Before  *string  `json:"before"`
	After   *string  `json:"after"`
	Symbols []symbol `json:"symbols"`
	Context bool     `json:"context,omitempty"`
	Blocker string   `json:"blocker,omitempty"`
}

type hunk struct {
	Block        *blockAnnotation  `json:"block,omitempty"`
	ID           string            `json:"id"`
	Header       string            `json:"header"`
	Lines        []*line           `json:"lines"`
	Explanations map[string]string `json:"explanations"`
}

type line struct {
	Kind     string   `json:"kind"`
	Text     string   `json:"text"`
	Old      *int     `json:"old"`
	New      *int     `json:"new"`
	ID       string   `json:"id,omitempty"`
	Features []string `json:"features,omitempty"`
}

type feature struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type symbol struct {
	Name string `json:"name"`
	Line int    `json:"line"`
}

type edge struct {
	Feature    string `json:"feature"`
	From       string `json:"from"`
	To         string `json:"to"`
	Label      string `json:"label,omitempty"`
	Confidence string `json:"confidence,omitempty"`
}

type blockAnnotation struct {
	Title        string               `json:"title"`
	Requirements []string             `json:"requirements"`
	Rationale    map[string]rationale `json:"rationale"`
}

type analysisSection struct {
	Heading string `json:"heading"`
	Body    string `json:"body"`
}

type rationale struct {
	Sections    []analysisSection `json:"sections,omitempty"`
	Intent      string            `json:"intent"`
	Evidence    string            `json:"evidence"`
	Uncertainty string            `json:"uncertainty,omitempty"`
}

type annotations struct {
	Blocks       map[string]blockAnnotation   `json:"blocks,omitempty"`
	Snapshot     string                       `json:"snapshot"`
	Features     []feature                    `json:"features"`
	Assignments  map[string][]string          `json:"assignments,omitempty"`
	Explanations map[string]map[string]string `json:"explanations,omitempty"`
	ContextFiles []string                     `json:"contextFiles"`
	Depths       map[string]int               `json:"depths"`
	Symbols      map[string][]symbol          `json:"symbols"`
	Edges        []edge                       `json:"edges"`
}

func (r *review) changedLines() map[string]*line {
	lines := make(map[string]*line)
	for _, f := range r.Files {
		for _, h := range f.Hunks {
			for _, l := range h.Lines {
				if l.ID != "" {
					lines[l.ID] = l
				}
			}
		}
	}
	return lines
}
