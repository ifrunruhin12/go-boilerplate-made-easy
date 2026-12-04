package wizard

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"go-boiletplate-made-easy/internal/verifier"
)

var warningStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("3"))

func (m *Model) generatedOverview(guideAvailable bool) string {
	body := titleStyle.Render("Project generated successfully!") + "\n\n" + m.summary() + "\n"
	body += ownershipOverview(guideAvailable)
	if !m.state.Verify {
		body += "\n\nPre-publication tests and build were skipped."
	}
	return body + "\n\nNext steps\n  " + cleanTerminalText(strings.Join(NextSteps(m.state, m.dir), "\n  "))
}

func ownershipOverview(guideAvailable bool) string {
	guide := "Missing"
	if guideAvailable {
		guide = "Available"
	}
	return "AGENTS.md:   " + guide + "\n\n" +
		"Managed: GBME infrastructure\n" +
		"Shared: Generated files with extension points\n" +
		"Application-owned: Resource code and untracked files"
}

func (m *Model) projectBody() string {
	p := m.project
	switch {
	case p.canceling:
		return m.spinner.View() + " Canceling project inspection..."
	case p.running != "":
		return m.spinner.View() + " " + p.running + "..."
	case p.page == summaryPage && p.overview == "":
		return "Project summary unavailable. Use verification to inspect this directory."
	case p.page == summaryPage:
		return p.overview
	case p.showJSON:
		return p.json
	default:
		return p.text
	}
}

func (m *Model) projectFooter() string {
	p := m.project
	if p.running != "" {
		return "Esc cancel | Ctrl+C cancel and finish"
	}
	if p.page == summaryPage {
		strict := "off"
		if p.strict {
			strict = "on"
		}
		return "1 Summary | 2 Context | 3 Verify | 4 Go checks | 5/Enter Finish\nS Strict " + strict + " | Arrows/PgUp/PgDn scroll"
	}
	if p.page == contextPage && p.json != "" {
		format := "JSON"
		if p.showJSON {
			format = "text"
		}
		return "Esc summary | J " + format + " | Arrows/PgUp/PgDn scroll"
	}
	return "Esc summary | Arrows/PgUp/PgDn scroll"
}

func projectError(label string, err error) string {
	return errorStyle.Render(label) + "\n\n" + cleanTerminalText(err.Error())
}

func verificationReport(result verifier.Result, withGo bool) string {
	title := "Offline verification"
	if withGo {
		title = "Go verification"
	}
	if result.Strict {
		title += " (strict)"
	}
	if len(result.Checks) == 0 {
		return titleStyle.Render(title) + "\n\nNo verification result was returned."
	}
	outcome := errorStyle.Render("Failed")
	if result.Successful() {
		outcome = selectedStyle.Render("Passed")
	}
	warnings := "warnings"
	if result.Summary.Warnings == 1 {
		warnings = "warning"
	}
	var body strings.Builder
	fmt.Fprintf(&body, "%s — %s\n%d passed | %d %s | %d failed | %d skipped\n",
		titleStyle.Render(title), outcome, result.Summary.Passed, result.Summary.Warnings, warnings, result.Summary.Failed, result.Summary.Skipped)
	for _, showFindings := range []bool{true, false} {
		for _, check := range result.Checks {
			isFinding := check.Status == verifier.Warning || check.Status == verifier.Failed
			if isFinding != showFindings {
				continue
			}
			status := "[" + string(check.Status) + "]"
			switch check.Status {
			case verifier.Warning:
				status = warningStyle.Render(status)
			case verifier.Failed:
				status = errorStyle.Render(status)
			}
			fmt.Fprintf(&body, "\n%s %s\n%s\n", status, cleanTerminalText(check.ID), cleanTerminalText(check.Message))
			for _, path := range check.Files {
				fmt.Fprintf(&body, "  %s\n", cleanTerminalText(path))
			}
			if check.Guidance != "" {
				fmt.Fprintf(&body, "  %s\n", cleanTerminalText(check.Guidance))
			}
		}
	}
	return strings.TrimSpace(body.String())
}
