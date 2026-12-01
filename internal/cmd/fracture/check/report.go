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
	if format == "json" {
		return writeJSON(w, scope, commit, plan)
	}
	label := string(scope)
	if commit != "" {
		label += " " + commit
	}
	if !plan.Mixed() {
		_, err := fmt.Fprintf(w, "No supported refactors mixed with other edits in %s.\n", label)
		return err
	}
	if _, err := fmt.Fprintf(w, "Refactors mixed with other edits in %s.\n", label); err != nil {
		return err
	}
	for _, rename := range plan.Renames {
		if _, err := fmt.Fprintf(w, "%s:%d: %s\n", rename.Path(), rename.Line(), rename.Describe()); err != nil {
			return err
		}
	}
	for _, path := range plan.Remaining {
		if _, err := fmt.Fprintf(w, "Other edits in %s\n", path); err != nil {
			return err
		}
	}
	return nil
}

func writeJSON(w io.Writer, scope gitchange.Scope, commit string, plan split.Plan) error {
	result := report{Scope: scope, Commit: commit, Mixed: plan.Mixed()}
	if result.Mixed {
		result.Remaining = plan.Remaining
		for _, rename := range plan.Renames {
			result.Findings = append(result.Findings, finding{
				Kind: string(rename.Kind()), File: rename.Path(),
				Line: rename.Line(), Description: rename.Describe(),
			})
		}
	}
	return json.MarshalEncode(jsontext.NewEncoder(w), result)
}
