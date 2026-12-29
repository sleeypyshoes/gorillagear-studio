//go:build !linux && !windows

package suite

func HowWarm() *Heat { return nil }

func OwnPower() Power { return Power{} }
