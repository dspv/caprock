package daemon

import (
	"context"
	"path/filepath"

	"github.com/dspv/caprock/internal/brain"
	"github.com/dspv/caprock/internal/projects"
)

// newInstructions builds the drafts of projects' instructions (ADR-122):
// the listed projects as the projects service keeps them, the repository's
// own instruction files read at a project's root, and a project frame sent
// whenever a project's draft state changes. Its Engine is the brain's,
// set once that is built.
func (d *Daemon) newInstructions() *brain.Instructions {
	return &brain.Instructions{
		Store: d.store, Log: d.log,
		Project: func(id int64) (brain.InstructionsProject, bool) {
			if d.projs == nil {
				return brain.InstructionsProject{}, false
			}
			p, ok := d.projs.Project(id)
			if !ok {
				return brain.InstructionsProject{}, false
			}
			text, suggest := projects.InstructionsOf(p.Defaults)
			return brain.InstructionsProject{ID: p.ID, Root: filepath.FromSlash(p.Root), Current: text, Suggest: suggest}, true
		},
		Files: func(root string) []brain.InstructionsFile {
			var out []brain.InstructionsFile
			for _, f := range projects.ReadInstructionFiles(root) {
				out = append(out, brain.InstructionsFile{Name: f.Name, Text: f.Text})
			}
			return out
		},
		Changed: func(id int64) {
			if d.projs != nil {
				d.projs.Publish(id)
			}
		},
	}
}

// suggestInstructions is what the brain tells when a read kept a decision:
// the project the session's folder is in is asked for a suggestion, in the
// background, under the daemon's context. Instructions.Suggest decides
// whether one is written (its switch, once a day, new decisions only).
func (d *Daemon) suggestInstructions(ctx context.Context) func(cwd string) {
	return func(cwd string) {
		if d.projs == nil || d.instr == nil {
			return
		}
		p, ok := d.projs.ProjectFor(cwd)
		if !ok {
			return
		}
		d.instr.SuggestLater(ctx, p.ID)
	}
}
