package shoots

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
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
	partFile     = "part.json"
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

// Found is a project's own folder as its small files say: which project it is and what its parts are. A folder carried
// here on a drive, or fetched from another machine, can be one of a project Studio hasn't heard of yet.
type Found struct {
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	Folder string      `json:"folder"`
	Parts  []FoundPart `json:"parts"`
}

// FoundPart is one part's folder. Number is its place in the order when the folder was made (its name begins with it), or 0.
type FoundPart struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Number int    `json:"number"`
}

func said(file, kind string) (id, name, project string) {
	data, err := os.ReadFile(file)
	if err != nil || len(data) > 1<<16 {
		return "", "", ""
	}
	var v struct {
		Format  string `json:"format"`
		Version int    `json:"version"`
		ID      string `json:"id"`
		Name    string `json:"name"`
		Project string `json:"project"`
	}
	if json.Unmarshal(data, &v) != nil || v.Format != kind || v.Version > folderFormat {
		return "", "", ""
	}
	return v.ID, v.Name, v.Project
}

// ProjectFolders lists every project's own folder in the listed folders, with its parts in the order they were made in.
// The same project in two listed folders is given once, with the parts of both.
func ProjectFolders(roots []string) []Found {
	all, at := []Found{}, map[string]int{}
	for _, root := range roots {
		entries, _ := os.ReadDir(root)
		for _, e := range entries {
			folder := filepath.Join(root, e.Name())
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			id, name, _ := said(filepath.Join(folder, projectFile), "project")
			if id == "" {
				continue
			}
			i, seen := at[id]
			if !seen {
				i, at[id] = len(all), len(all)
				all = append(all, Found{ID: id, Name: cmp.Or(name, e.Name()), Folder: folder, Parts: []FoundPart{}})
			}
			parts, _ := os.ReadDir(folder)
			for _, p := range parts {
				pid, pname, of := said(filepath.Join(folder, p.Name(), partFile), "part")
				if !p.IsDir() || pid == "" || (of != "" && of != id) || slices.ContainsFunc(all[i].Parts, func(x FoundPart) bool { return x.ID == pid }) {
					continue
				}
				number, _ := strconv.Atoi(strings.SplitN(p.Name(), " ", 2)[0])
				all[i].Parts = append(all[i].Parts, FoundPart{ID: pid, Name: cmp.Or(pname, p.Name()), Number: max(number, 0)})
			}
		}
	}
	for i := range all {
		slices.SortStableFunc(all[i].Parts, func(a, b FoundPart) int {
			if (a.Number == 0) != (b.Number == 0) {
				return cmp.Compare(b.Number, a.Number) // the ones with no number last
			}
			return cmp.Or(cmp.Compare(a.Number, b.Number), cmp.Compare(a.Name, b.Name))
		})
	}
	return all
}
