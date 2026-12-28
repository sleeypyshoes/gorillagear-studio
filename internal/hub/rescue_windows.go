package hub

import (
	"path/filepath"
	"strings"
)

func sameDrive(a, b string) bool {
	return strings.EqualFold(filepath.VolumeName(a), filepath.VolumeName(b))
}
