package rescue

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// drives are the parts of what is plugged in by USB, or says that it can be taken out. The card a Pi runs from is neither.
func drives() ([]Drive, bool) {
	if runtime.GOOS == "android" {
		return nil, false
	}
	return drivesIn("/sys/block", "/proc/self/mounts"), true
}

func drivesIn(sys, mounts string) []Drive {
	at := map[string]string{}
	b, _ := os.ReadFile(mounts)
	for line := range strings.Lines(string(b)) {
		if f := strings.Fields(line); len(f) > 1 && strings.HasPrefix(f[0], "/dev/") {
			if _, been := at[filepath.Base(f[0])]; !been {
				at[filepath.Base(f[0])] = unescaped(f[1])
			}
		}
	}
	var out []Drive
	disks, _ := os.ReadDir(sys)
	for _, disk := range disks {
		name, dir := disk.Name(), filepath.Join(sys, disk.Name())
		real, _ := filepath.EvalSymlinks(dir)
		if number(filepath.Join(dir, "removable")) != 1 && !strings.Contains(real, "/usb") {
			continue
		}
		parts, _ := filepath.Glob(filepath.Join(dir, name+"*", "partition"))
		for i := range parts {
			parts[i] = filepath.Dir(parts[i])
		}
		if len(parts) == 0 {
			parts = []string{dir}
		}
		var these []Drive
		system := false
		for _, p := range parts {
			d := Drive{ID: filepath.Base(p), Size: number(filepath.Join(p, "size")) * sector}
			d.Place = at[d.ID]
			d.Opens = d.Place != ""
			if d.Opens {
				d.Name = filepath.Base(d.Place)
			}
			system = system || d.Place == "/" || strings.HasPrefix(d.Place, "/boot")
			if d.Size >= 64<<20 { // a reader with no card in it has none, and small parts hold no footage
				these = append(these, d)
			}
		}
		if !system {
			out = append(out, these...)
		}
	}
	return out
}

// unescaped undoes how a space is written in the list of mounts.
func unescaped(s string) string {
	return strings.NewReplacer(`\040`, " ", `\011`, "\t", `\134`, `\`).Replace(s)
}

func number(path string) int64 {
	b, _ := os.ReadFile(path)
	n, _ := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	return n
}

func openDrive(d Drive) (Card, int64, error) {
	f, err := os.Open("/dev/" + d.ID)
	if err != nil {
		return nil, 0, err
	}
	return f, d.Size, nil
}
