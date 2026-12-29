//go:build ios || (!linux && !windows && !darwin)

package suite

// An iPhone's or iPad's come from the app: FromPhoneApp.
func HowWarm() *Heat { return nil }

func OwnPower() Power { return Power{} }
