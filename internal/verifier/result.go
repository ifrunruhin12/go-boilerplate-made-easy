package verifier

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
)

const Schema = 1

type Status string

const (
	Passed  Status = "passed"
	Warning Status = "warning"
	Failed  Status = "failed"
	Skipped Status = "skipped"
)

type Severity string

const (
	Info         Severity = "info"
	WarnSeverity Severity = "warning"
	Error        Severity = "error"
)

type Result struct {
	Schema  int              `json:"schema"`
	Project *ProjectIdentity `json:"project,omitempty"`
	Strict  bool             `json:"strict"`
	Summary Summary          `json:"summary"`
	Checks  []Check          `json:"checks"`
}

type ProjectIdentity struct {
	Name   string `json:"name"`
	Module string `json:"module"`
}

type Summary struct {
	Passed   int `json:"passed"`
	Warnings int `json:"warnings"`
	Failed   int `json:"failed"`
	Skipped  int `json:"skipped"`
}

type Check struct {
	ID       string    `json:"id"`
	Category string    `json:"category"`
	Name     string    `json:"name"`
	Status   Status    `json:"status"`
	Severity Severity  `json:"severity"`
	Message  string    `json:"message"`
	Files    []string  `json:"files,omitempty"`
	Guidance string    `json:"guidance,omitempty"`
	Metadata *Metadata `json:"metadata,omitempty"`
}

type Metadata struct {
	ManifestSchema int    `json:"manifest_schema,omitempty"`
	Reason         string `json:"reason,omitempty"`
}

func (r Result) Successful() bool {
	return r.Summary.Failed == 0 && (!r.Strict || r.Summary.Warnings == 0)
}

func (r *Result) add(check Check) {
	slices.Sort(check.Files)
	check.Files = slices.Compact(check.Files)
	switch check.Status {
	case Passed:
		check.Severity = Info
		r.Summary.Passed++
	case Skipped:
		check.Severity = Info
		r.Summary.Skipped++
	case Warning:
		check.Severity = WarnSeverity
		r.Summary.Warnings++
	case Failed:
		check.Severity = Error
		r.Summary.Failed++
	}
	r.Checks = append(r.Checks, check)
}

type checkSpec struct{ id, category, name string }

func (s checkSpec) result(status Status, message string, files []string, guidance string) Check {
	return Check{ID: s.id, Category: s.category, Name: s.name, Status: status, Message: message, Files: files, Guidance: guidance}
}

func (s checkSpec) compare(files []string, status Status, pass, finding, guidance string) Check {
	if len(files) == 0 {
		return s.result(Passed, pass, nil, "")
	}
	return s.result(status, finding, files, guidance)
}

func WriteJSON(w io.Writer, r Result) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

func WriteText(w io.Writer, r Result) error {
	if _, err := fmt.Fprint(w, "GBME verification"); err != nil {
		return err
	}
	if r.Project != nil {
		if _, err := fmt.Fprintf(w, " for %s (%s)", r.Project.Name, r.Project.Module); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintln(w); err != nil {
		return err
	}
	for _, check := range r.Checks {
		if _, err := fmt.Fprintf(w, "[%s] %s %s\n", check.Status, check.ID, check.Message); err != nil {
			return err
		}
		for _, path := range check.Files {
			if _, err := fmt.Fprintf(w, "  %s\n", path); err != nil {
				return err
			}
		}
		if check.Guidance != "" {
			if _, err := fmt.Fprintf(w, "  %s\n", check.Guidance); err != nil {
				return err
			}
		}
	}
	outcome := "passed"
	if !r.Successful() {
		outcome = "failed"
	}
	if r.Strict {
		outcome += " (strict mode)"
	}
	warnings := "warnings"
	if r.Summary.Warnings == 1 {
		warnings = "warning"
	}
	_, err := fmt.Fprintf(w, "%d passed, %d %s, %d failed, %d skipped. Verification %s.\n",
		r.Summary.Passed, r.Summary.Warnings, warnings, r.Summary.Failed, r.Summary.Skipped, outcome)
	return err
}
