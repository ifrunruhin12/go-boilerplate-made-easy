package wizard

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"go-boiletplate-made-easy/internal/config"
	"go-boiletplate-made-easy/internal/generator"
	"go-boiletplate-made-easy/internal/verifier"
)

func generateForInspection(t *testing.T, p config.Project) *Model {
	t.Helper()
	if p.Name == "" {
		p.Name = "inspection-api"
	}
	m := NewModel(t.Context(), State{Project: p, Parent: t.TempDir()}, generator.Engine{Version: "wizard-test"})
	reachReview(t, m)
	complete(t, m, press(m, tea.KeyEnter))
	if m.phase != succeeded {
		t.Fatal(m.err)
	}
	return m
}

func finishProjectCommand(t *testing.T, m *Model, cmd tea.Cmd) tea.Cmd {
	t.Helper()
	for _, msg := range executeCommand(cmd) {
		if _, ok := msg.(projectResultMsg); ok {
			_, cmd := m.Update(msg)
			return cmd
		}
	}
	t.Fatal("project operation did not complete")
	return nil
}

func TestGeneratedProjectSummary(t *testing.T) {
	p := config.Project{
		Name: "team-api", Module: "example.com/team/api", HTTP: "fiber", Database: "postgres",
		Redis: true, Docker: true, OpenAPI: true,
	}
	m := generateForInspection(t, p)
	for _, want := range []string{
		"Project:     team-api", "Module:      example.com/team/api", "HTTP:        fiber", "Database:    postgres",
		"Redis:       Enabled", "Docker:      Enabled", "OpenAPI:     Enabled", "Output:      " + m.dir,
		"AGENTS.md:   Available", "Managed: GBME infrastructure", "Shared: Generated files",
		"Application-owned: Resource code", "docker compose up --build",
	} {
		if !strings.Contains(ansi.Strip(m.body()), want) {
			t.Errorf("summary missing %q", want)
		}
	}
	for _, want := range []string{"1 Summary", "2 Context", "3 Verify", "4 Go checks", "5/Enter Finish", "Strict off"} {
		if !strings.Contains(m.footer(), want) {
			t.Errorf("actions missing %q", want)
		}
	}
	if msg := press(m, '5')(); msg != (tea.QuitMsg{}) {
		t.Fatal("finish did not exit")
	}
}

func TestAgentContextViewer(t *testing.T) {
	m := generateForInspection(t, config.Project{OpenAPI: true})
	if err := os.WriteFile(filepath.Join(m.dir, "application-note.txt"), []byte("application content"), 0644); err != nil {
		t.Fatal(err)
	}
	var called string
	m.readContext = func(dir string) (generator.ProjectContext, error) {
		called = dir
		return generator.Context(dir)
	}
	m.Update(tea.WindowSizeMsg{Width: 32, Height: 14})
	cmd := press(m, '2')
	if called != "" || !strings.Contains(m.body(), "Reading agent context") {
		t.Fatal("context operation did not enter its async running state")
	}
	finishProjectCommand(t, m, cmd)
	if called != m.dir {
		t.Fatalf("context loaded for %q, want %q", called, m.dir)
	}
	c, err := generator.Context(m.dir)
	if err != nil {
		t.Fatal(err)
	}
	var text, json strings.Builder
	if err := generator.WriteContext(&text, c, "text"); err != nil {
		t.Fatal(err)
	}
	if err := generator.WriteContext(&json, c, "json"); err != nil {
		t.Fatal(err)
	}
	if m.body() != text.String() || !strings.Contains(m.body(), "application-note.txt: application") {
		t.Fatal("context viewer differs from the canonical text or omitted an application file")
	}
	before := m.View().Content
	press(m, tea.KeyPgDown)
	if m.View().Content == before {
		t.Fatal("long context did not scroll")
	}
	press(m, 'j')
	if m.body() != json.String() || !strings.Contains(m.footer(), "J text") {
		t.Fatal("JSON view differs from the canonical JSON")
	}
	press(m, 'j')
	if m.body() != text.String() {
		t.Fatal("failed to return to text")
	}
	press(m, tea.KeyEscape)
	if m.project.page != summaryPage {
		t.Fatal("context did not return to summary")
	}
}

func TestContextViewerErrorsAndEmptyState(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		err        error
	}{
		{"missing", "Agent context unavailable", os.ErrNotExist},
		{"read error", "context read failed", errors.New("context read failed")},
		{"empty", "No agent context was returned", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := generateForInspection(t, config.Project{})
			m.readContext = func(string) (generator.ProjectContext, error) { return generator.ProjectContext{}, tc.err }
			finishProjectCommand(t, m, press(m, '2'))
			if !strings.Contains(m.body(), tc.want) || strings.Contains(m.footer(), "J JSON") {
				t.Fatal(m.body())
			}
			press(m, '1')
			if m.project.page != summaryPage {
				t.Fatal("could not return to summary")
			}
		})
	}
}

func TestProjectVerificationResults(t *testing.T) {
	m := generateForInspection(t, config.Project{})
	t.Setenv("PATH", t.TempDir())
	verify := func(expect ...string) {
		t.Helper()
		finishProjectCommand(t, m, press(m, '3'))
		for _, want := range expect {
			if !strings.Contains(ansi.Strip(m.body()), want) {
				t.Errorf("missing %q in %s", want, m.body())
			}
		}
		rendered := ansi.Strip(m.body())
		for _, status := range []string{"[failed]", "[warning]"} {
			if index := strings.Index(rendered, status); index >= 0 && index > strings.Index(rendered, "[passed]") {
				t.Errorf("%s check should appear before passed checks", status)
			}
		}
		m.Update(tea.WindowSizeMsg{Width: 38, Height: 14})
		before := m.View().Content
		press(m, tea.KeyPgDown)
		if m.View().Content == before {
			t.Fatal("verification report did not scroll")
		}
		press(m, tea.KeyEscape)
	}
	verify("Offline verification — Passed", "[passed] manifest.valid", "[skipped] go.test", "0 warnings | 0 failed")
	if err := os.WriteFile(filepath.Join(m.dir, "README.md"), []byte("custom shared documentation\n"), 0644); err != nil {
		t.Fatal(err)
	}
	verify("Offline verification — Passed", "[warning] generated_files.modified_shared", "README.md", "1 warning | 0 failed")
	press(m, 's')
	verify("Offline verification (strict) — Failed", "[warning] generated_files.modified_shared", "1 warning | 0 failed")
	if err := os.Remove(filepath.Join(m.dir, "cmd/server/main.go")); err != nil {
		t.Fatal(err)
	}
	press(m, 's')
	verify("Offline verification — Failed", "[failed] generated_files.required", "cmd/server/main.go", "[skipped] go.build")
}

func TestGoVerificationRunsOutsideUpdate(t *testing.T) {
	m := generateForInspection(t, config.Project{})
	press(m, 's')
	started := make(chan verifier.Options, 1)
	release := make(chan struct{})
	finished := make(chan tea.Msg, 1)
	expectedDir := m.dir
	m.verifyProject = func(_ context.Context, dir string, opts verifier.Options) verifier.Result {
		if dir != expectedDir {
			t.Errorf("Go verification used %q, want %q", dir, expectedDir)
		}
		started <- opts
		<-release
		return verifier.Result{
			Strict: opts.Strict, Summary: verifier.Summary{Passed: 2, Failed: 1, Skipped: 1},
			Checks: []verifier.Check{
				{ID: "go.format", Status: verifier.Passed, Message: "Go formatting passed."},
				{ID: "go.test", Status: verifier.Failed, Message: "Go tests timed out.", Guidance: "Increase --timeout or run the check directly."},
				{ID: "go.vet", Status: verifier.Passed, Message: "Go vet passed."},
				{ID: "go.build", Status: verifier.Skipped, Message: "Build skipped."},
			},
		}
	}
	cmd := press(m, '4')
	if !strings.Contains(m.body(), "Running Go verification") || !strings.Contains(m.body(), "strict mode") {
		t.Fatal(m.body())
	}
	go runProjectCommand(cmd, finished)
	select {
	case opts := <-started:
		if !opts.Go || !opts.Strict || opts.Timeout != verifier.DefaultTimeout {
			t.Errorf("unexpected options %+v", opts)
		}
	case <-time.After(3 * time.Second):
		t.Error("verification did not start")
	}
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 16})
	if m.width != 40 || press(m, '4') != nil {
		t.Error("verification blocked resize or allowed duplicate submission")
	}
	close(release)
	awaitProjectResult(t, m, finished)
	for _, want := range []string{"Go verification (strict) — Failed", "2 passed | 0 warnings | 1 failed | 1 skipped", "Go tests timed out.", "Increase --timeout", "[skipped] go.build"} {
		if !strings.Contains(ansi.Strip(m.body()), want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestCancelGoVerification(t *testing.T) {
	for _, quit := range []bool{false, true} {
		name := "return to summary"
		if quit {
			name = "finish after cleanup"
		}
		t.Run(name, func(t *testing.T) {
			m := generateForInspection(t, config.Project{})
			canceled := make(chan struct{})
			release := make(chan struct{})
			finished := make(chan tea.Msg, 1)
			m.verifyProject = func(ctx context.Context, _ string, _ verifier.Options) verifier.Result {
				<-ctx.Done()
				close(canceled)
				<-release
				return verifier.Result{}
			}
			go runProjectCommand(press(m, '4'), finished)
			var cmd tea.Cmd
			if quit {
				cmd = ctrlC(m)
			} else {
				cmd = press(m, tea.KeyEscape)
			}
			if cmd != nil || !strings.Contains(m.body(), "Canceling project inspection") {
				t.Error("returned before cancellation and cleanup")
			}
			select {
			case <-canceled:
			case <-time.After(3 * time.Second):
				t.Error("verification context was not canceled")
			}
			close(release)
			cmd = awaitProjectResult(t, m, finished)
			if m.project.page != summaryPage || m.project.running != "" || (cmd != nil) != quit {
				t.Fatal("cancellation did not finish as expected")
			}
			if quit {
				if _, ok := cmd().(tea.QuitMsg); !ok {
					t.Fatal("cleanup did not lead to a quit")
				}
			}
		})
	}
}

// These commands return a single project completion among spinner messages.
func runProjectCommand(cmd tea.Cmd, result chan<- tea.Msg) {
	for _, msg := range executeCommand(cmd) {
		if _, ok := msg.(projectResultMsg); ok {
			result <- msg
			return
		}
	}
}

func awaitProjectResult(t *testing.T, m *Model, finished <-chan tea.Msg) tea.Cmd {
	t.Helper()
	select {
	case msg := <-finished:
		_, cmd := m.Update(msg)
		return cmd
	case <-time.After(3 * time.Second):
		t.Fatal("verification did not finish")
		return nil
	}
}

func TestExistingProjectWorkflow(t *testing.T) {
	generated := generateForInspection(t, config.Project{Name: "existing-api", Redis: true})
	t.Chdir(generated.dir)
	open := func(m *Model) {
		t.Helper()
		m.Update(tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
		if m.phase != opening || m.input.Value() != "." {
			t.Fatal("existing-project workflow did not default to the current directory")
		}
	}
	m := testModel(t, nil)
	typeText(m, "retained-name")
	open(m)
	m.input.SetValue(filepath.Join(generated.dir, "missing"))
	if cmd := press(m, tea.KeyEnter); cmd != nil || m.err == nil || m.phase != opening {
		t.Fatal("accepted a missing directory")
	}
	press(m, tea.KeyEscape)
	if m.phase != editing || m.input.Value() != "retained-name" {
		t.Fatal("opening a project did not preserve the new project form")
	}
	open(m)
	finishProjectCommand(t, m, press(m, tea.KeyEnter))
	if m.phase != succeeded || m.project.generated || !strings.Contains(m.body(), "existing-api") || !strings.Contains(m.body(), "Redis:       Enabled") {
		t.Fatal(m.body())
	}
	finishProjectCommand(t, m, press(m, '2'))
	if !strings.Contains(m.body(), "GBME context") || !strings.Contains(m.body(), "redis") {
		t.Fatal(m.body())
	}
	if err := os.Remove(filepath.Join(generated.dir, generator.ManifestName)); err != nil {
		t.Fatal(err)
	}
	m = testModel(t, nil)
	open(m)
	finishProjectCommand(t, m, press(m, tea.KeyEnter))
	if !strings.Contains(m.body(), "Project summary unavailable") {
		t.Fatal(m.body())
	}
	finishProjectCommand(t, m, press(m, '3'))
	if !strings.Contains(m.body(), "Project manifest is missing") {
		t.Fatal(m.body())
	}
}
