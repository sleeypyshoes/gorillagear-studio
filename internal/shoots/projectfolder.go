package shoots

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// A project's own folder, as PiPrompter makes it (its projectfolder.py):
//
//	Projects/
//	  Potato history/     project.json says which project it is
//	    1 Intro/          part.json says which part it is
//	      2026-12-26 2319 Potato intro/
//	    Unsorted/         filmed for the project, with no part chosen
//	    Scripts/          a copy of each of the project's scripts
//	    Edit/             Ready to edit
//
// A folder is known by the id in its small file, never by its name.
const (
	projectFile  = "project.json"
	EditFolder   = "Edit"
	scriptFolder = "Scripts"
	folderFormat = 1
)

// ProjectOf returns the id of the project whose folder dir is, or "".
func ProjectOf(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, projectFile))
	if err != nil {
		return ""
	}
	var said struct {
		Format  string `json:"format"`
		Version int    `json:"version"`
		ID      string `json:"id"`
	}
	if json.Unmarshal(data, &said) != nil || said.Format != "project" || said.Version > folderFormat {
		return ""
	}
	return said.ID
}

// ProjectFolder returns the folder of the project a recording was made in, and
// that project's id: a recording is kept in a part's folder in it. Both are ""
// for a recording kept anywhere else.
func ProjectFolder(recording string) (string, string) {
	folder := filepath.Dir(filepath.Dir(filepath.Clean(recording)))
	if id := ProjectOf(folder); id != "" {
		return folder, id
	}
	return "", ""
}

// homes returns every folder that recordings are kept in: the given ones, and
// the parts' folders of each project's folder in them.
func homes(roots []string) []string {
	all := []string{}
	for _, root := range roots {
		all = append(all, root)
		entries, _ := os.ReadDir(root)
		for _, e := range entries {
			project := filepath.Join(root, e.Name())
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || ProjectOf(project) == "" {
				continue
			}
			parts, _ := os.ReadDir(project)
			for _, p := range parts {
				if p.IsDir() && !strings.HasPrefix(p.Name(), ".") && p.Name() != EditFolder && p.Name() != scriptFolder {
					all = append(all, filepath.Join(project, p.Name()))
				}
			}
		}
	}
	return all
}
