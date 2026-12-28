package hub

import (
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// projectFolder is the folder that all of a project is kept in, on this machine: what belongs to the whole project, such as
// its Premiere project, goes at the top of it. It is "" if the project has none here.
func (h *Hub) projectFolder(id string) (string, error) {
	p, dirs, err := h.projectNow(id)
	if err != nil {
		return "", err
	}
	for _, part := range p.Parts {
		for _, rec := range part.Recordings {
			if folder, of := shoots.ProjectFolder(dirs[rec.ID]); of == p.ID {
				return folder, nil
			}
		}
	}
	// Filmed before projects had folders: its edits have one of their own, beside the shoots
	if p.Edit != nil && suite.Exists(p.Edit.Folder) {
		return p.Edit.Folder, nil
	}
	return "", nil
}
