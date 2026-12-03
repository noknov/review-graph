package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const blobLimit = 2_000_000

var (
	hunkHeader  = regexp.MustCompile(`^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@`)
	diffBlocker = regexp.MustCompile(`(?m)^(old mode|new mode|new file mode 160000|deleted file mode 160000|Binary files |GIT binary patch|Submodule )`)
	objectID    = regexp.MustCompile(`^(?:[a-f0-9]{40}|[a-f0-9]{64})$`)
)

func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func fileID(path string) string { return "file:" + digest(path)[:24] }

type repository struct {
	dir string
	env []string
}

func (r repository) git(args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	cmd.Env = r.env
	out, err := cmd.Output()
	if exit, ok := err.(*exec.ExitError); ok {
		return nil, fmt.Errorf("git %s: %s", args[0], bytes.TrimSpace(exit.Stderr))
	}
	return out, err
}

func openRepository(dir string) (repository, error) {
	root, err := (repository{dir: dir}).git("rev-parse", "--show-toplevel")
	return repository{dir: strings.TrimSuffix(string(root), "\n")}, err
}

func (r repository) commit(ref string) (string, error) {
	out, err := r.git("rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	return strings.TrimSpace(string(out)), err
}

func (r repository) blob(ref, path string) *string {
	if !objectID.MatchString(ref) {
		return nil
	}
	object := ref + ":" + path
	size, err := r.git("cat-file", "-s", object)
	if err != nil {
		return nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(size)))
	if err != nil || n > blobLimit {
		return nil
	}
	data, err := r.git("cat-file", "blob", object)
	if err != nil || bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return nil
	}
	value := string(data)
	return &value
}

func capture(r repository, baseRef, headRef string) (*review, error) {
	base, err := r.commit(baseRef)
	if err != nil {
		return nil, err
	}
	head, err := r.commit(headRef)
	if err != nil {
		return nil, err
	}
	flags := []string{"--literal-pathspecs", "diff", "--no-renames", "--no-ext-diff", "--no-textconv", "--no-color", "--no-relative", "--ignore-submodules=none"}
	paths, err := r.git(append(flags, "--name-only", "-z", base, head, "--")...)
	if err != nil {
		return nil, err
	}
	status, err := r.git("status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return nil, err
	}
	result := &review{
		Snapshot: digest(base + "\n" + head), Base: base, Head: head, Dirty: len(status) > 0,
		Files: []*file{}, Edges: []edge{},
		Features: []feature{{"unassigned", "Unassigned", "Needs human or AI classification."}},
	}
	for _, raw := range bytes.Split(paths, []byte{0}) {
		if len(raw) == 0 {
			continue
		}
		if !utf8.Valid(raw) {
			return nil, fmt.Errorf("Git path is not valid UTF-8: %q", raw)
		}
		path := string(raw)
		patch, err := r.git(append(flags, "--patch", "--unified=3", "--output-indicator-new=+", "--output-indicator-old=-", "--output-indicator-context= ", base, head, "--", path)...)
		if err != nil {
			return nil, err
		}
		f := &file{
			ID: fileID(path), Path: path, Depth: 1, Hunks: []*hunk{}, Symbols: []symbol{},
			Before: r.blob(base, path), After: r.blob(head, path),
		}
		f.parsePatch(result.Snapshot, patch)
		result.Files = append(result.Files, f)
	}
	return result, nil
}

func (f *file) parsePatch(snapshot string, patch []byte) {
	if !utf8.Valid(patch) {
		f.Blocker = "Non-UTF-8 patch; inspect the original Git diff."
		return
	}
	if diffBlocker.Match(patch) {
		f.Blocker = "Binary, mode or submodule change; inspect original Git diff."
	}
	var current *hunk
	var old, next, sequence int
	for _, row := range strings.Split(string(patch), "\n") {
		if match := hunkHeader.FindStringSubmatch(row); match != nil {
			old, _ = strconv.Atoi(match[1])
			next, _ = strconv.Atoi(match[2])
			current = &hunk{
				ID: f.ID + ":h" + strconv.Itoa(len(f.Hunks)), Header: row,
				Lines: []*line{}, Explanations: map[string]string{},
			}
			f.Hunks = append(f.Hunks, current)
			continue
		}
		if current == nil || row == "" {
			continue
		}
		switch row[0] {
		case '\\':
			f.Blocker = "Patch has newline metadata; inspect original Git diff."
			continue
		case ' ', '+', '-':
		default:
			continue
		}
		l := &line{Kind: row[:1], Text: row[1:]}
		if row[0] != '+' {
			number := old
			l.Old = &number
			old++
		}
		if row[0] != '-' {
			number := next
			l.New = &number
			next++
		}
		if row[0] != ' ' {
			sequence++
			l.ID = digest(fmt.Sprintf("%s\x00%s\x00%d\x00%s", snapshot, f.Path, sequence, row))[:32]
			l.Features = []string{"unassigned"}
		}
		current.Lines = append(current.Lines, l)
	}
	if len(f.Hunks) == 0 && f.Blocker == "" {
		f.Blocker = "No textual hunks; inspect original Git diff."
	}
}
