// Package suite implements the parts of the GORILLAGEAR Studio contract that
// let apps on one machine find each other: the manifest, the shared folder,
// the ping and the PIN switch.
package suite

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Machine kinds, as written in a manifest's runs_on.
const (
	Pi      = "pi"
	Windows = "windows"
	Mac     = "mac"
	Linux   = "linux"
)

// DefaultDir is the shared Studio folder for this system.
func DefaultDir() (string, error) {
	if runtime.GOOS == "windows" {
		if base := os.Getenv("LOCALAPPDATA"); base != "" {
			return filepath.Join(base, "GorillaGear", "Studio"), nil
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	switch runtime.GOOS {
	case "windows":
		return filepath.Join(home, "AppData", "Local", "GorillaGear", "Studio"), nil
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "GorillaGear", "Studio"), nil
	}
	return filepath.Join(home, ".local", "share", "gorillagear", "studio"), nil
}

// Kind says what sort of machine this is.
func Kind() string {
	switch runtime.GOOS {
	case "windows":
		return Windows
	case "darwin":
		return Mac
	}
	model, _ := os.ReadFile("/proc/device-tree/model")
	if strings.Contains(string(model), "Raspberry Pi") {
		return Pi
	}
	return Linux
}

// MachineName is the name used in the ping and in jobs.json.
func MachineName() string {
	name, err := os.Hostname()
	if err != nil || name == "" {
		return "this-machine"
	}
	return strings.TrimSuffix(strings.ToLower(name), ".local")
}
