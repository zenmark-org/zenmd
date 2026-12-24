package session

// CanImport reports whether a page can be made in the open folder (engine/page-import): as CreatePageFrom, it needs a
// writable folder, not one file on its own.
func (s *Session) CanImport() error {
	if err := s.writable(); err != nil {
		return err
	}
	if err := s.folderOnly(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ws == nil {
		return errNoWorkspace
	}
	return nil
}

// SaveImported runs save with the root of the open folder, under CanImport. The watcher shows what was written. The
// error is not logged here: it may name the page.
func (s *Session) SaveImported(save func(root string) (string, error)) (string, error) {
	if err := s.writable(); err != nil {
		return "", err
	}
	if err := s.CanImport(); err != nil {
		return "", err
	}
	s.mu.Lock()
	ws := s.ws
	s.mu.Unlock()
	if ws == nil {
		return "", errNoWorkspace
	}
	return save(ws.Root())
}
