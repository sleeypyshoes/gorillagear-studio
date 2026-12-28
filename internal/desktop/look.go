package desktop

// Look is what the taskbar shows for our windows. They belong to the browser that opened them, so without it Windows groups them
// with that browser, and shows its icon and its name.
type Look struct {
	ID      string // the same as on the Start menu's shortcut, which is how Windows knows they belong together
	Name    string
	Program string // opens the app again, once a window is pinned to the taskbar. Its own icon is the one shown
	Args    string
}
