package screen

// Event is one screenshot taken from the clipboard after Print Screen or Win+Shift+S.
type Event struct {
	PNG    []byte
	Source string // printscreen, snip
}
