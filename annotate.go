package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var featureID = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func annotate(r *review, a *annotations, loadBlob func(string, string) *string) error {
	if a.Snapshot != r.Snapshot {
		return fmt.Errorf("annotation snapshot mismatch")
	}
	ids := make(map[string]bool)
	for _, f := range a.Features {
		switch f.ID {
		case "all", "unassigned", "__proto__", "constructor", "prototype":
			return fmt.Errorf("reserved feature ID %q", f.ID)
		}
		if ids[f.ID] || !featureID.MatchString(f.ID) {
			return fmt.Errorf("invalid or duplicate feature ID %q", f.ID)
		}
		if strings.TrimSpace(f.Name) == "" {
			return fmt.Errorf("feature %q needs a name", f.ID)
		}
		ids[f.ID] = true
	}
	lines := r.changedLines()
	for id, owners := range a.Assignments {
		l := lines[id]
		if l == nil || len(owners) == 0 {
			return fmt.Errorf("invalid assignment %q", id)
		}
		l.Features = nil
		for _, owner := range owners {
			if !ids[owner] {
				return fmt.Errorf("unknown feature %q in assignment %q", owner, id)
			}
			if !slices.Contains(l.Features, owner) {
				l.Features = append(l.Features, owner)
			}
		}
	}
	files := make(map[string]*file)
	hunks := make(map[string]*hunk)
	for _, f := range r.Files {
		files[f.ID] = f
		for _, h := range f.Hunks {
			hunks[h.ID] = h
		}
	}
	for id, block := range a.Blocks {
		h := hunks[id]
		if h == nil {
			return fmt.Errorf("unknown block %q", id)
		}
		if err := validateBlock(block, ids); err != nil {
			return fmt.Errorf("block %q: %w", id, err)
		}
		h.Block = &block
	}
	for id, explanation := range a.Explanations {
		if hunks[id] == nil || explanation == nil {
			return fmt.Errorf("invalid explanation %q", id)
		}
		for owner := range explanation {
			if !ids[owner] {
				return fmt.Errorf("unknown feature %q in explanation %q", owner, id)
			}
		}
		hunks[id].Explanations = explanation
	}
	for _, path := range a.ContextFiles {
		id := fileID(path)
		if path == "" || files[id] != nil {
			return fmt.Errorf("invalid or duplicate context path %q", path)
		}
		before, after := loadBlob(r.Base, path), loadBlob(r.Head, path)
		if after == nil || before == nil || *after != *before {
			return fmt.Errorf("context must be an unchanged UTF-8 file: %q", path)
		}
		f := &file{ID: id, Path: path, Depth: 2, Before: before, After: after, Context: true, Symbols: []symbol{}, Hunks: []*hunk{}}
		r.Files = append(r.Files, f)
		files[id] = f
	}
	for id, depth := range a.Depths {
		if files[id] == nil || depth < 1 || depth > 30 {
			return fmt.Errorf("invalid depth for file %q", id)
		}
		files[id].Depth = depth
	}
	for id, symbols := range a.Symbols {
		f := files[id]
		if f == nil || symbols == nil {
			return fmt.Errorf("invalid symbols for file %q", id)
		}
		count := 0
		if f.After != nil && *f.After != "" {
			count = strings.Count(strings.TrimSuffix(*f.After, "\n"), "\n") + 1
		}
		for _, s := range symbols {
			if s.Line < 1 || s.Line > count {
				return fmt.Errorf("invalid line for symbol %q in %q", s.Name, f.Path)
			}
		}
		f.Symbols = symbols
	}
	for _, e := range a.Edges {
		if !ids[e.Feature] || (files[e.From] == nil && e.From != "req:"+e.Feature) || files[e.To] == nil {
			return fmt.Errorf("invalid edge %q to %q for feature %q", e.From, e.To, e.Feature)
		}
		if e.Confidence != "" && e.Confidence != "observed" && e.Confidence != "inferred" {
			return fmt.Errorf("invalid edge confidence %q", e.Confidence)
		}
	}
	r.Edges = append([]edge{}, a.Edges...)
	r.Features = append(append([]feature{}, a.Features...), feature{
		"unassigned", "Unassigned", "Blocks without a confirmed requirement.",
	})
	return nil
}

func validateBlock(block blockAnnotation, ids map[string]bool) error {
	if len(block.Requirements) > 0 && strings.TrimSpace(block.Title) == "" {
		return fmt.Errorf("assigned blocks need a title")
	}
	seen := make(map[string]bool)
	for _, id := range block.Requirements {
		if !ids[id] || seen[id] {
			return fmt.Errorf("unknown or duplicate requirement %q", id)
		}
		seen[id] = true
	}
	for _, id := range block.Requirements {
		if _, ok := block.Rationale[id]; !ok {
			return fmt.Errorf("missing rationale for %q", id)
		}
	}
	for id, explanation := range block.Rationale {
		if !seen[id] {
			return fmt.Errorf("rationale refers to requirement %q outside this block", id)
		}
		for _, section := range explanation.Sections {
			if strings.TrimSpace(section.Heading) == "" || strings.TrimSpace(section.Body) == "" {
				return fmt.Errorf("extra section for %q needs a heading and body", id)
			}
		}
		if strings.TrimSpace(explanation.Intent) == "" || strings.TrimSpace(explanation.Evidence) == "" {
			return fmt.Errorf("rationale for %q needs intent and evidence", id)
		}
	}
	return nil
}

func annotationTemplate(r *review) annotations {
	result := annotations{
		Snapshot: r.Snapshot, Features: []feature{}, Blocks: map[string]blockAnnotation{},
		ContextFiles: []string{}, Depths: map[string]int{}, Symbols: map[string][]symbol{}, Edges: []edge{},
	}
	for _, f := range r.Files {
		for _, h := range f.Hunks {
			result.Blocks[h.ID] = blockAnnotation{Requirements: []string{}, Rationale: map[string]rationale{}}
		}
	}
	return result
}
