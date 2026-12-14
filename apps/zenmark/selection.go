package app

// The selection menu (ui/selection-menu): the calls the menu on selected text makes. Each is one line to the session;
// the text and the words are never logged here or there.

// SelectionInfo is what the menu asks about text selected in a page: whether spelling marks the word, the term it
// names and the glossaries of the folder, in one call.
func (z *Zen) SelectionInfo(path, text string) (SelectionInfo, error) {
	return z.s.SelectionInfo(path, text)
}

// AddWord adds a word to the dictionary of the open folder, or with global of every folder.
func (z *Zen) AddWord(word string, global bool) error {
	if err := requireFeature("editor"); err != nil {
		return err
	}
	return z.s.AddWord(word, global)
}

// RemoveWord takes a word out of the dictionary (Undo of the status line).
func (z *Zen) RemoveWord(word string, global bool) error {
	if err := requireFeature("editor"); err != nil {
		return err
	}
	return z.s.RemoveWord(word, global)
}
