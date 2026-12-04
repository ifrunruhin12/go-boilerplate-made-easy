package wizard

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"go-boiletplate-made-easy/internal/generator"
	"go-boiletplate-made-easy/internal/verifier"
)

type projectPage int

const (
	summaryPage projectPage = iota
	contextPage
	verificationPage
)

type projectSession struct {
	page                 projectPage
	overview, text, json string
	running              string
	generated, showJSON  bool
	strict               bool
	canceling, quitAfter bool
}

type projectResultMsg struct{ text, json string }

func (m *Model) enterOpenProject() tea.Cmd {
	m.phase, m.err = opening, nil
	m.viewport.GotoTop()
	m.resetInput()
	m.input.CharLimit = 4096
	m.input.SetValue(".")
	m.input.CursorEnd()
	return m.input.Focus()
}

func (m *Model) updateOpenProject(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		m.phase = editing
		return m.enter(Name)
	case "enter":
		dir, err := resolveDirectory(m.input.Value())
		m.err = err
		if err != nil {
			return nil
		}
		m.dir, m.phase = dir, succeeded
		m.project = projectSession{}
		return m.startProjectWork(summaryPage, "Opening project", func(context.Context) projectResultMsg {
			manifest, err := generator.Load(dir)
			if err != nil {
				return projectResultMsg{text: projectError("Project summary unavailable", err) + "\n\nUse verification to inspect this directory."}
			}
			return projectResultMsg{text: titleStyle.Render("Project summary") + "\n\n" +
				projectConfiguration(manifest.Project, dir) + "\n" + ownershipOverview(agentGuideAvailable(dir))}
		})
	case "pgup", "pgdown":
		return m.scrollProject(msg)
	default:
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return cmd
	}
}

func (m *Model) updateProject(msg tea.KeyPressMsg) tea.Cmd {
	p := &m.project
	key := msg.String()
	if p.running != "" {
		if key == "esc" {
			m.cancelProjectWork(false)
		}
		return nil
	}
	switch key {
	case "q":
		return tea.Quit
	case "esc", "1":
		p.page = summaryPage
		m.viewport.GotoTop()
		return nil
	}
	if p.page == contextPage && key == "j" && p.json != "" {
		p.showJSON = !p.showJSON
		m.viewport.GotoTop()
		return nil
	}
	if p.page != summaryPage {
		return m.scrollProject(msg)
	}
	switch key {
	case "2":
		return m.loadContext()
	case "3", "4":
		return m.runVerification(key == "4")
	case "s":
		p.strict = !p.strict
		return nil
	case "5", "enter":
		return tea.Quit
	default:
		return m.scrollProject(msg)
	}
}

func (m *Model) scrollProject(msg tea.Msg) tea.Cmd {
	m.refreshViewport()
	var cmd tea.Cmd
	m.viewport, cmd = m.viewport.Update(msg)
	return cmd
}

func (m *Model) startProjectWork(page projectPage, status string, work func(context.Context) projectResultMsg) tea.Cmd {
	p := &m.project
	p.page, p.running, p.showJSON = page, status, false
	p.text, p.json = "", ""
	m.viewport.GotoTop()
	ctx, cancel := context.WithCancel(m.ctx)
	return m.startWork(cancel, func() tea.Msg { return work(ctx) })
}

func (m *Model) cancelProjectWork(quit bool) {
	m.project.canceling = true
	m.project.quitAfter = m.project.quitAfter || quit
	m.cancel()
}

func (m *Model) completeProjectWork(msg projectResultMsg) tea.Cmd {
	p := &m.project
	if p.running == "" {
		return nil
	}
	p.running = ""
	m.cancel, m.done = nil, nil
	m.viewport.GotoTop()
	if p.canceling {
		quit := p.quitAfter
		p.canceling, p.quitAfter, p.page = false, false, summaryPage
		if quit {
			return tea.Quit
		}
		return nil
	}
	if p.page == summaryPage {
		p.overview = msg.text
	} else {
		p.text, p.json = msg.text, msg.json
	}
	return nil
}

func (m *Model) loadContext() tea.Cmd {
	dir, read := m.dir, m.readContext
	return m.startProjectWork(contextPage, "Reading agent context", func(context.Context) projectResultMsg {
		project, err := read(dir)
		if err != nil {
			return projectResultMsg{text: projectError("Agent context unavailable", err)}
		}
		if project.Schema == 0 {
			return projectResultMsg{text: "No agent context was returned for this project."}
		}
		var text, json strings.Builder
		if err := generator.WriteContext(&text, project, "text"); err != nil {
			return projectResultMsg{text: projectError("Could not render agent context", err)}
		}
		if err := generator.WriteContext(&json, project, "json"); err != nil {
			return projectResultMsg{text: cleanTerminalText(text.String()) + "\n\n" + projectError("JSON view unavailable", err)}
		}
		return projectResultMsg{text: cleanTerminalText(text.String()), json: json.String()}
	})
}

func (m *Model) runVerification(withGo bool) tea.Cmd {
	dir, verify := m.dir, m.verifyProject
	opts := verifier.Options{Go: withGo, Strict: m.project.strict, Timeout: verifier.DefaultTimeout}
	status := "Running offline verification"
	if withGo {
		status = fmt.Sprintf("Running Go verification (up to %s per Go command, using local dependencies)", opts.Timeout)
	}
	if opts.Strict {
		status += " in strict mode"
	}
	return m.startProjectWork(verificationPage, status, func(ctx context.Context) projectResultMsg {
		return projectResultMsg{text: verificationReport(verify(ctx, dir, opts), withGo)}
	})
}

func agentGuideAvailable(dir string) bool {
	info, err := os.Lstat(filepath.Join(dir, "AGENTS.md"))
	return err == nil && info.Mode().IsRegular()
}

func cleanTerminalText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, ansi.Strip(s))
}
