//go:build darwin && !ios

package suite

import (
	"context"
	"os/exec"
	"time"
)

// HowWarm: a Mac gives no reading without being an administrator.
func HowWarm() *Heat { return nil }

func OwnPower() Power {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	said, _ := exec.CommandContext(ctx, "/usr/bin/pmset", "-g", "batt").Output()
	return macPower(string(said))
}
