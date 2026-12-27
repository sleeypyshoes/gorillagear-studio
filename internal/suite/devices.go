package suite

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path/filepath"
	"regexp"
	"slices"
	"time"
)

// The shared PIN. Multicam hasn't confirmed these names yet, so they are all
// here and nowhere else.
const (
	CookieName  = "gg_device"
	pinFile     = "pin.json"
	devicesFile = "devices.json"
	switchName  = "security.json"
	seenEvery   = time.Hour
)

// Device is one row of devices.json. A device can have more than one.
type Device struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Kind  string `json:"kind,omitempty"` // what it is, as it said itself: only for showing
	Token string `json:"token_sha256"`
	Via   string `json:"via"`
	Added int64  `json:"added"`
	Seen  int64  `json:"seen"`
}

var pinRule = regexp.MustCompile(`^[0-9]{4,8}$`)

// ErrPINFiles means the PIN is on but its files are missing or damaged, so no
// other device may in until that is put right on the machine itself.
var ErrPINFiles = errors.New("the PIN files are missing or damaged")

// PIN is the machine's PIN, to show on its own screen.
func PIN(dir string) (string, error) {
	var f struct {
		Version int    `json:"version"`
		PIN     string `json:"pin"`
	}
	if readFile(filepath.Join(dir, pinFile), &f) != nil || f.Version > 1 || !pinRule.MatchString(f.PIN) {
		return "", ErrPINFiles
	}
	return f.PIN, nil
}

// Devices lists the devices that have been let in.
func Devices(dir string) ([]Device, error) {
	var f struct {
		Version int       `json:"version"`
		Devices *[]Device `json:"devices"`
	}
	if readFile(filepath.Join(dir, devicesFile), &f) != nil || f.Version > 1 || f.Devices == nil {
		return nil, ErrPINFiles
	}
	return *f.Devices, nil
}

func tokenSum(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// LetIn says whether a device's cookie is on the list, and notes that it was
// used, at most once an hour.
func LetIn(dir, token string) (bool, error) {
	if _, err := PIN(dir); err != nil {
		return false, err
	}
	list, err := Devices(dir)
	if err != nil || token == "" {
		return false, err
	}
	sum := tokenSum(token)
	i := slices.IndexFunc(list, func(d Device) bool { return subtle.ConstantTimeCompare([]byte(d.Token), []byte(sum)) == 1 })
	if i < 0 {
		return false, nil
	}
	if now := time.Now(); now.Sub(time.UnixMilli(list[i].Seen)) > seenEvery {
		// Not being able to note it is no reason to refuse.
		changeDevices(dir, func(rows []fields) []fields {
			for _, r := range rows {
				if field(r, "token_sha256") == sum {
					r["seen"], _ = json.Marshal(now.UnixMilli())
				}
			}
			return rows
		}, "")
	}
	return true, nil
}

// AddDevice lets a device in and returns the token for its cookie.
func AddDevice(dir, name string) (string, error) {
	token := rand.Text()
	return token, addDevice(dir, token, name, "", "pin")
}

// AllowDevice lets in a device that has its token already, as somebody said yes to it.
func AllowDevice(dir, token, name, kind string) error {
	return addDevice(dir, token, name, kind, "allowed")
}

func addDevice(dir, token, name, kind, via string) error {
	now, sum := time.Now().UnixMilli(), tokenSum(token)
	row, _ := json.Marshal(Device{ID: rand.Text()[:8], Name: name, Kind: kind, Token: sum, Via: via, Added: now, Seen: now})
	var added fields
	json.Unmarshal(row, &added)
	return changeDevices(dir, func(rows []fields) []fields {
		if slices.ContainsFunc(rows, func(r fields) bool { return field(r, "token_sha256") == sum }) {
			return rows // another app was quicker
		}
		return append(rows, added)
	}, "")
}

// NameDevice notes what a device says it is, if that isn't known yet.
func NameDevice(dir, token, name, kind string) error {
	list, err := Devices(dir)
	sum := tokenSum(token)
	i := slices.IndexFunc(list, func(d Device) bool { return d.Token == sum })
	if err != nil || i < 0 || list[i].Kind != "" || kind == "" {
		return err
	}
	return changeDevices(dir, func(rows []fields) []fields {
		for _, r := range rows {
			if field(r, "id") == list[i].ID {
				r["kind"], _ = json.Marshal(kind)
				if name != "" && field(r, "via") == "pin" { // one that asked gave its name then
					r["name"], _ = json.Marshal(name)
				}
			}
		}
		return rows
	}, "")
}

// DeviceOf is the id of the device a token belongs to.
func DeviceOf(dir, token string) (string, bool) {
	list, err := Devices(dir)
	if err != nil || token == "" {
		return "", false
	}
	sum := tokenSum(token)
	for _, d := range list {
		if subtle.ConstantTimeCompare([]byte(d.Token), []byte(sum)) == 1 {
			return d.ID, true
		}
	}
	return "", false
}

// AddWindow gives a device that is in already one more token, for a window with cookies of its own. It takes the place
// of the last one for that window, and goes when the device is removed. A device that is out by now gets none.
func AddWindow(dir, id, window string) (string, error) {
	token, now, known := rand.Text(), time.Now().UnixMilli(), false
	by := "window " + window
	err := changeDevices(dir, func(rows []fields) []fields {
		var d Device
		for _, r := range rows {
			if field(r, "id") == id {
				d.Name, d.Via, known = field(r, "name"), field(r, "via"), true
			}
		}
		if !known {
			return rows
		}
		row, _ := json.Marshal(Device{ID: id, Name: d.Name, Token: tokenSum(token), Via: d.Via, Added: now, Seen: now})
		var added fields
		json.Unmarshal(row, &added)
		added["by"], _ = json.Marshal(by)
		rows = slices.DeleteFunc(rows, func(r fields) bool { return field(r, "id") == id && field(r, "by") == by })
		return append(rows, added)
	}, "")
	if err == nil && !known {
		err = errors.New("that device is signed out")
	}
	if err != nil {
		return "", err
	}
	return token, nil
}

// RemoveDevice takes a device off, with every row it has.
func RemoveDevice(dir, id string) error {
	return changeDevices(dir, func(rows []fields) []fields {
		return slices.DeleteFunc(rows, func(r fields) bool { return field(r, "id") == id })
	}, id)
}

func field(row fields, name string) string {
	var s string
	json.Unmarshal(row[name], &s)
	return s
}

// changeDevices never makes the file: if it is gone while a PIN is on, that is
// for a person to put right.
func changeDevices(dir string, change func([]fields) []fields, removed string) error {
	return ChangeShared(filepath.Join(dir, devicesFile), func(f fields) (err error) {
		var rows []fields
		if f["devices"] == nil || json.Unmarshal(f["devices"], &rows) != nil {
			return ErrPINFiles
		}
		if f["devices"], err = json.Marshal(append([]fields{}, change(rows)...)); err != nil || removed == "" {
			return err
		}
		var gone []string
		json.Unmarshal(f["removed"], &gone)
		if !slices.Contains(gone, removed) {
			gone = append(gone, removed)
		}
		f["removed"], err = json.Marshal(gone)
		return err
	})
}

// SetPIN changes the PIN and signs every other device out. It is only for the
// machine's own screen, and it also puts damaged files right. The switch is
// left as it is.
func SetPIN(dir, pin string) error {
	if !pinRule.MatchString(pin) {
		return errors.New("a PIN is 4 to 8 numbers")
	}
	list, listErr := Devices(dir)
	// The list goes first, so nobody signed in with the old PIN stays in.
	err := replaceShared(filepath.Join(dir, devicesFile), func(f fields) (err error) {
		var gone []string
		json.Unmarshal(f["removed"], &gone)
		if listErr == nil {
			for _, d := range list {
				if !slices.Contains(gone, d.ID) {
					gone = append(gone, d.ID)
				}
			}
		}
		f["devices"] = json.RawMessage("[]")
		f["removed"], err = json.Marshal(append([]string{}, gone...))
		return err
	})
	if err != nil {
		return err
	}
	return replaceShared(filepath.Join(dir, pinFile), func(f fields) (err error) {
		f["pin"], err = json.Marshal(pin)
		return err
	})
}

// RequirePIN turns the switch for every app on this machine.
func RequirePIN(dir string, on bool) error {
	if on {
		if _, err := PIN(dir); err != nil {
			return err
		}
		if _, err := Devices(dir); err != nil {
			return err
		}
	}
	return replaceShared(filepath.Join(dir, switchName), func(f fields) (err error) {
		f["pin_required"], err = json.Marshal(on)
		return err
	})
}
