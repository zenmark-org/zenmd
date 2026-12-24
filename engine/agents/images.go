package agents

import (
	"encoding/base64"
	"encoding/json"
	"errors"
)

// Photos on a request (engine/page-import): the claude preset gets them as image blocks on its standard input, a model
// server on this Mac as image parts with a data: address. A command of your own gets text only.

// Image is one picture sent with a request.
type Image struct {
	Mime string
	Data []byte
}

// ActionImport is page import: Text is the whole prompt, as engine/pageimport made it, and Images are its photos.
const ActionImport = "import"

// MaxImportPrompt is the longest import prompt, in characters: a text file of 48,000 characters and the template,
// the plugins' syntax and the category titles around it.
const MaxImportPrompt = 120000

// ErrTextOnly is what photos given to a command of your own come to.
var ErrTextOnly = errors.New("This agent gets text only. Choose another agent for photos.")

// TakesImages reports whether the agent can be sent photos: the claude preset and model servers.
func (a Agent) TakesImages() bool { return a.Endpoint != "" || a.Preset == PresetClaude }

// DataMarker is a marker line that none of the texts holds, the same for the same texts while the program runs. A
// prompt puts it above and below what is data.
func DataMarker(texts ...string) string {
	n := 0
	return nextMark(secret, &n, texts...)
}

// claudeInput is the one line the claude preset reads with --input-format stream-json: a user message of the text, then
// the photos.
func claudeInput(prompt string, images []Image) ([]byte, error) {
	content := []any{map[string]any{"type": "text", "text": prompt}}
	for _, im := range images {
		content = append(content, map[string]any{"type": "image", "source": map[string]any{
			"type": "base64", "media_type": im.Mime, "data": base64.StdEncoding.EncodeToString(im.Data),
		}})
	}
	b, err := json.Marshal(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": content}})
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// chatMessagesWith is the messages of a request as they go on the wire: as they are, and with photos the last one as
// parts, the text and then an image_url with a data: address for each.
func chatMessagesWith(msgs []Message, images []Image) []any {
	out := make([]any, len(msgs))
	for i, m := range msgs {
		out[i] = m
	}
	if len(images) == 0 || len(msgs) == 0 {
		return out
	}
	last := msgs[len(msgs)-1]
	parts := []any{map[string]any{"type": "text", "text": last.Content}}
	for _, im := range images {
		parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]any{
			"url": "data:" + im.Mime + ";base64," + base64.StdEncoding.EncodeToString(im.Data),
		}})
	}
	out[len(out)-1] = map[string]any{"role": last.Role, "content": parts}
	return out
}

// The permission to receive photos is its own: allowing text does not allow them, and the reverse.

// AllowedImages reports whether this very command was allowed to receive photos.
func (s *Store) AllowedImages(a Agent) bool {
	if !a.Usable() {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read().Images[a.ID] == fingerprint(a)
}

// AllowImages remembers that the agent, as its command is now, may receive photos.
func (s *Store) AllowImages(a Agent) error {
	if !a.Usable() {
		return errors.New("The program of this agent was not found, so it cannot be allowed.")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.read()
	if f.Images == nil {
		f.Images = map[string]string{}
	}
	f.Images[a.ID] = fingerprint(a)
	return s.write(f)
}
