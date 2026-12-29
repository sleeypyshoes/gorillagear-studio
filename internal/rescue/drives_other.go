//go:build !windows && !linux

package rescue

func drives() ([]Drive, bool) { return nil, false }

func openDrive(Drive) (Card, int64, error) { return nil, 0, ErrNoDrive }
