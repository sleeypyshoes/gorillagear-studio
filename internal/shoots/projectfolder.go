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
	folder := Above(filepath.Dir(filepath.Clean(recording)))
	if id := ProjectOf(folder); id != "" {
		return folder, id
	}
	return "", ""
}

// RecordingsFolder is where a project laid out the newer way keeps its parts' folders (Suhail, 28 and 29 December
// 2026: the edits at the top of a project's folder, the rest tucked below). Nothing makes that layout yet; it is read
// wherever a part's folder is looked for. PiPrompter reads it the same way (projectfolder.py).
const RecordingsFolder = "Recordings"

// Above gives the project's folder a part's folder is in: the one above it, or above the Recordings folder it is in.
func Above(part string) string {
	in := filepath.Dir(filepath.Clean(part))
	if filepath.Base(in) == RecordingsFolder && !has(in, projectFile) && !has(in, partFile) {
		return filepath.Dir(in)
	}
	return in
}

// partDirs gives every folder in a project's folder that a part's folder can be: those at its top, and those in its
// Recordings folder. Which of them are parts is for the caller to say.
func partDirs(project string) []string {
	all := []string{}
	for _, in := range []string{project, filepath.Join(project, RecordingsFolder)} {
		if in != project && has(in, partFile) {
			break // a part called Recordings: what is in it are its recordings
		}
		entries, _ := os.ReadDir(in)
		for _, e := range entries {
			dir := filepath.Join(in, e.Name())
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || in == project && e.Name() == RecordingsFolder && !has(dir, partFile) {
				continue
			}
			all = append(all, dir)
		}
	}
	return all
}

// Deepest is how many folders inside each other are looked into for a project's folder: people keep projects in folders of
// their own, such as a show with a folder for each series.
const Deepest = 8

// projectDirs returns every project's folder in the listed folders, however deep in plain folders it is kept. A plain
// folder is any folder that isn't a project's or a recording's: nothing marks it. Nothing inside a project's folder or a
// recording is looked for, and a name that begins with a dot is passed over.
func projectDirs(roots []string) []string {
	all, seen := []string{}, map[string]bool{}
	var look func(dir string, deep int)
	look = func(dir string, deep int) {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			in := filepath.Join(dir, e.Name())
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || seen[in] {
				continue
			}
			seen[in] = true
			if ProjectOf(in) != "" {
				all = append(all, in)
			} else if deep < Deepest && !has(in, projectFile) && !has(in, "shoot.json") { // one we can't read is left alone
				look(in, deep+1)
			}
		}
	}
	for _, root := range roots {
		look(root, 1)
	}
	return all
}

func has(dir, file string) bool {
	_, err := os.Stat(filepath.Join(dir, file))
	return err == nil
}

// NotParts are the folders at the top of a project's folder that hold no recordings: the edit, the scripts, a folder
// for each editor, the finished videos, sounds, and what only the apps need. PiPrompter keeps the same list
// (projectfolder.py).
var NotParts = []string{EditFolder, scriptFolder, RecordingsFolder, "Premiere", "DaVinci Resolve", "Final Cut Pro", "Finished", "Sounds", "Sounds and music", "Studio's own files"}

// Folders is every folder that recordings are kept in.
func Folders(roots []string) []string { return homes(roots) }

// homes returns every folder that recordings are kept in: the given ones, and
// the parts' folders of each project's folder in them.
func homes(roots []string) []string {
	all := slices.Clone(roots)
	for _, project := range projectDirs(roots) {
		for _, dir := range partDirs(project) {
			// A part that happens to be called Finished says by its part.json that it is a part
			if filepath.Dir(dir) != project || !slices.Contains(NotParts, filepath.Base(dir)) || has(dir, partFile) {
				all = append(all, dir)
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

// ProjectFolders lists every project's own folder in the listed folders, however deep in folders of the person's own, with its parts in the order they were made in.
// The same project in two listed folders is given once, with the parts of both.
func ProjectFolders(roots []string) []Found {
	all, at := []Found{}, map[string]int{}
	for _, folder := range projectDirs(roots) {
		id, name, _ := said(filepath.Join(folder, projectFile), "project")
		if id == "" {
			continue
		}
		i, seen := at[id]
		if !seen {
			i, at[id] = len(all), len(all)
			all = append(all, Found{ID: id, Name: cmp.Or(name, filepath.Base(folder)), Folder: folder, Parts: []FoundPart{}})
		}
		for _, dir := range partDirs(folder) {
			p := filepath.Base(dir)
			pid, pname, of := said(filepath.Join(dir, partFile), "part")
			if pid == "" || (of != "" && of != id) || slices.ContainsFunc(all[i].Parts, func(x FoundPart) bool { return x.ID == pid }) {
				continue
			}
			number, _ := strconv.Atoi(strings.SplitN(p, " ", 2)[0])
			all[i].Parts = append(all[i].Parts, FoundPart{ID: pid, Name: cmp.Or(pname, p), Number: max(number, 0)})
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
