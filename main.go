package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

//go:embed skills/reviewgraph/SKILL.md
var skillInstructions []byte

const usage = `ReviewGraph
Usage:
  review-graph skill [--install [--skills-dir PATH]]
  review-graph prepare --base REF [--head REF]
  review-graph render --dir DIRECTORY
  review-graph capture --base REF [--head REF] --out PATH
  review-graph template --snapshot PATH --out PATH
  review-graph render (--snapshot PATH [--annotations PATH] | --demo) --out PATH
  review-graph serve (--snapshot PATH [--annotations PATH] | --demo) [--port N] [--open]
`

func main() {
	if err := run(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "ReviewGraph:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Print(usage)
		return nil
	}
	command := args[0]
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	switch command {
	case "skill":
		skillsDir := flags.String("skills-dir", "", "skills directory (defaults to ~/.agents/skills)")
		install := flags.Bool("install", false, "install or update the bundled user skill")
		if err := parseFlags(flags, args[1:]); err != nil {
			return err
		}
		if !*install {
			if *skillsDir != "" {
				return fmt.Errorf("--skills-dir requires --install")
			}
			_, err := os.Stdout.Write(skillInstructions)
			return err
		}
		if *skillsDir == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return err
			}
			*skillsDir = filepath.Join(home, ".agents", "skills")
		}
		dest := filepath.Join(*skillsDir, "reviewgraph", "SKILL.md")
		if err := writePrivate(dest, skillInstructions); err != nil {
			return err
		}
		fmt.Println(dest)
		return nil
	case "capture", "prepare":
		base := flags.String("base", "", "base commit or ref (required)")
		head := flags.String("head", "HEAD", "head commit or ref")
		var out string
		if command == "capture" {
			flags.StringVar(&out, "out", "", "snapshot output path (required)")
		}
		if err := parseFlags(flags, args[1:]); err != nil {
			return err
		}
		if *base == "" {
			return fmt.Errorf("%s requires --base", command)
		}
		if command == "capture" && out == "" {
			return fmt.Errorf("capture requires --out")
		}
		repo, err := openRepository("")
		if err != nil {
			return err
		}
		r, err := capture(repo, *base, *head)
		if err != nil {
			return err
		}
		if command == "capture" {
			return writeJSON(out, r)
		}
		dir, err := os.MkdirTemp("", "reviewgraph-")
		if err != nil {
			return err
		}
		if err := writeJSON(filepath.Join(dir, "snapshot.json"), r); err != nil {
			os.RemoveAll(dir)
			return err
		}
		if err := writeJSON(filepath.Join(dir, "annotations.json"), annotationTemplate(r)); err != nil {
			os.RemoveAll(dir)
			return err
		}
		fmt.Println(dir)
		return nil
	case "template":
		snapshot := flags.String("snapshot", "", "snapshot JSON path (required)")
		out := flags.String("out", "", "annotation template path (required)")
		if err := parseFlags(flags, args[1:]); err != nil {
			return err
		}
		if *snapshot == "" || *out == "" {
			return fmt.Errorf("template requires --snapshot and --out")
		}
		sourcePath, err := filepath.Abs(*snapshot)
		if err != nil {
			return err
		}
		outputPath, err := filepath.Abs(*out)
		if err != nil {
			return err
		}
		if outputPath == sourcePath {
			return fmt.Errorf("write the annotation template to a separate file")
		}
		r, err := loadReview(*snapshot)
		if err != nil {
			return err
		}
		return writeJSON(*out, annotationTemplate(r))
	case "render", "serve":
		return runViewer(command, flags, args[1:])
	default:
		return fmt.Errorf("unknown command %q (see --help)", command)
	}
}

func parseFlags(flags *flag.FlagSet, args []string) error {
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	return nil
}

func runViewer(command string, flags *flag.FlagSet, args []string) error {
	snapshot := flags.String("snapshot", "", "snapshot JSON path")
	demo := flags.Bool("demo", false, "use the fictional order review demo")
	annotationsPath := flags.String("annotations", "", "annotation JSON path")
	var out, dir string
	var port int
	var open bool
	if command == "render" {
		flags.StringVar(&dir, "dir", "", "read prepared inputs and write review.html in this directory")
		flags.StringVar(&out, "out", "", "offline HTML output path")
	} else {
		flags.IntVar(&port, "port", 0, "loopback port (default: choose an available port)")
		flags.BoolVar(&open, "open", false, "open the review in the default browser")
	}
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	if dir != "" {
		if *demo || *snapshot != "" || *annotationsPath != "" {
			return fmt.Errorf("--dir supplies both snapshot and annotations")
		}
		*snapshot = filepath.Join(dir, "snapshot.json")
		*annotationsPath = filepath.Join(dir, "annotations.json")
		if out == "" {
			out = filepath.Join(dir, "review.html")
		}
	}
	if *demo == (*snapshot != "") {
		return fmt.Errorf("provide either --snapshot or --demo")
	}
	if *demo && *annotationsPath != "" {
		return fmt.Errorf("--annotations requires --snapshot")
	}
	if command == "render" && out == "" {
		return fmt.Errorf("render requires --out")
	}
	r, err := reviewData(*snapshot, *annotationsPath, *demo)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(r)
	if err != nil {
		return err
	}
	page := viewerPage(payload)
	if command == "render" {
		return writePrivate(out, page)
	}
	return serve(page, port, open)
}

func loadReview(path string) (*review, error) {
	var r review
	if err := loadJSON(path, &r, false); err != nil {
		return nil, err
	}
	if err := validateReview(&r); err != nil {
		return nil, err
	}
	return &r, nil
}

func reviewData(snapshot, annotationsPath string, demo bool) (*review, error) {
	if demo {
		return demoReview()
	}
	r, err := loadReview(snapshot)
	if err != nil || annotationsPath == "" {
		return r, err
	}
	var a annotations
	if err := loadJSON(annotationsPath, &a, true); err != nil {
		return nil, err
	}
	var loadBlob = func(string, string) *string { return nil }
	if len(a.ContextFiles) != 0 {
		repo, err := openRepository("")
		if err != nil {
			return nil, fmt.Errorf("read annotation context from the source repository: %w", err)
		}
		loadBlob = repo.blob
	}
	if err := annotate(r, &a, loadBlob); err != nil {
		return nil, err
	}
	return r, nil
}

func validateReview(r *review) error {
	if r.Snapshot == "" || r.Files == nil || r.Features == nil || r.Edges == nil {
		return fmt.Errorf("invalid snapshot: expected snapshot ID, files, features and edges")
	}
	for _, f := range r.Files {
		if f == nil || f.Hunks == nil {
			return fmt.Errorf("invalid snapshot file")
		}
		for _, h := range f.Hunks {
			if h == nil || h.Lines == nil {
				return fmt.Errorf("invalid snapshot hunk in %q", f.Path)
			}
			for _, l := range h.Lines {
				if l == nil {
					return fmt.Errorf("invalid snapshot line in %q", f.Path)
				}
			}
		}
	}
	return nil
}

func openBrowser(url string) {
	name := "xdg-open"
	args := []string{url}
	switch runtime.GOOS {
	case "darwin":
		name = "open"
	case "windows":
		name = "rundll32"
		args = []string{"url.dll,FileProtocolHandler", url}
	}
	cmd := exec.Command(name, args...)
	go func() {
		if err := cmd.Run(); err != nil {
			fmt.Fprintln(os.Stderr, "Open the printed URL in your browser:", err)
		}
	}()
}
