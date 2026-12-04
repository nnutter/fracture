package check

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"

	"github.com/nnutter/fracture/internal/gitchange"
	"github.com/nnutter/fracture/internal/split"
)

type finding struct {
	Kind        string `json:"kind"`
	File        string `json:"file"`
	Line        int    `json:"line"`
	Description string `json:"description"`
}

type report struct {
	Scope     gitchange.Scope `json:"scope"`
	Commit    string          `json:"commit,omitzero"`
	Mixed     bool            `json:"mixed"`
	Findings  []finding       `json:"findings"`
	Remaining []string        `json:"remaining"`
}

func writeReport(w io.Writer, format string, scope gitchange.Scope, commit string, plan split.Plan) error {
	result := newReport(scope, commit, plan)
	if format == "json" {
		return json.MarshalEncode(jsontext.NewEncoder(w), result)
	}
	return result.writeText(w)
}

func writeRangeReport(w io.Writer, format, revision string, reports []report) error {
	if format == "json" {
		return json.MarshalEncode(jsontext.NewEncoder(w), reports)
	}
	if len(reports) == 0 {
		_, err := fmt.Fprintf(w, "No commits to inspect in %s.\n", revision)
		return err
	}
	for _, result := range reports {
		if err := result.writeText(w); err != nil {
			return err
		}
	}
	return nil
}

func (r report) writeText(w io.Writer) error {
	label := string(r.Scope)
	if r.Commit != "" {
		if r.Scope == gitchange.ScopeCommit {
			label += " " + r.Commit
		} else {
			label += " against " + r.Commit
		}
	}
	if !r.Mixed {
		_, err := fmt.Fprintf(w, "No supported refactors mixed with other edits in %s.\n", label)
		return err
	}
	if _, err := fmt.Fprintf(w, "Refactors mixed with other edits in %s.\n", label); err != nil {
		return err
	}
	for _, edit := range r.Findings {
		if _, err := fmt.Fprintf(w, "%s:%d: %s\n", edit.File, edit.Line, edit.Description); err != nil {
			return err
		}
	}
	for _, path := range r.Remaining {
		if _, err := fmt.Fprintf(w, "Other edits in %s\n", path); err != nil {
			return err
		}
	}
	return nil
}

func newReport(scope gitchange.Scope, commit string, plan split.Plan) report {
	result := report{Scope: scope, Commit: commit, Mixed: plan.Mixed()}
	if result.Mixed {
		result.Remaining = plan.Remaining
		for _, edit := range plan.Findings {
			result.Findings = append(result.Findings, finding{
				Kind: string(edit.Kind()), File: edit.Path(),
				Line: edit.Line(), Description: edit.Describe(),
			})
		}
	}
	return result
}
