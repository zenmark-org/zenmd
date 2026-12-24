package agents

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func importReq(images ...Image) Request {
	return Request{Action: ActionImport, Text: "Read the recipe.", Images: images}
}

var testImage = Image{Mime: "image/jpeg", Data: []byte("\xff\xd8not really\xff\xd9")}

func recorded(t *testing.T, a Agent, r Request, file string) (args []string, stdin string) {
	t.Helper()
	var out strings.Builder
	if err := Ask(context.Background(), a, r, &out); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Args  []string `json:"args"`
		Stdin string   `json:"stdin"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	return got.Args, got.Stdin
}

func recordAgent(t *testing.T) (Agent, string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "got")
	t.Setenv("ZEN_HELPER_FILE", file)
	a := streamAgent(t, "record", "ZEN_HELPER_FILE")
	a.Run = append(a.Run, "--") // the test binary takes what follows as arguments, not as flags of its own
	return a, file
}

func TestClaudeInput(t *testing.T) {
	a, file := recordAgent(t)
	args, stdin := recorded(t, a, importReq(testImage, Image{"image/png", []byte("png")}), file)
	if got := strings.Join(args, " "); !strings.HasSuffix(got, "--input-format stream-json") {
		t.Errorf("args = %q", got)
	}
	if !strings.HasSuffix(stdin, "\n") || strings.Count(stdin, "\n") != 1 {
		t.Fatalf("stdin must be one line: %q", stdin)
	}
	var msg struct {
		Type    string `json:"type"`
		Message struct {
			Role    string `json:"role"`
			Content []struct {
				Type   string `json:"type"`
				Text   string `json:"text"`
				Source struct {
					Type      string `json:"type"`
					MediaType string `json:"media_type"`
					Data      string `json:"data"`
				} `json:"source"`
			} `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal([]byte(stdin), &msg); err != nil {
		t.Fatal(err)
	}
	c := msg.Message.Content
	if msg.Type != "user" || msg.Message.Role != "user" || len(c) != 3 {
		t.Fatalf("message = %+v", msg)
	}
	if c[0].Type != "text" || c[0].Text != "Read the recipe." {
		t.Errorf("text block = %+v", c[0])
	}
	if c[1].Type != "image" || c[1].Source.Type != "base64" || c[1].Source.MediaType != "image/jpeg" ||
		c[1].Source.Data != base64.StdEncoding.EncodeToString(testImage.Data) {
		t.Errorf("image block = %+v", c[1])
	}
	if c[2].Source.MediaType != "image/png" {
		t.Errorf("second image = %+v", c[2])
	}
}

func TestTextUnchanged(t *testing.T) {
	a, file := recordAgent(t)
	r := Request{Action: "explain", Title: "T", Text: "hello"}
	args, stdin := recorded(t, a, r, file)
	want, _ := Prompt(r)
	if stdin != want {
		t.Errorf("stdin = %q", stdin)
	}
	if strings.Contains(strings.Join(args, " "), "--input-format") {
		t.Errorf("text request got --input-format: %v", args)
	}
	// An import of a text file is a text request too.
	args, stdin = recorded(t, a, importReq(), file)
	if stdin != "Read the recipe." || strings.Contains(strings.Join(args, " "), "--input-format") {
		t.Errorf("text import: %q %v", stdin, args)
	}
	// A model server gets the same bytes as before for text.
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		b, _ := io.ReadAll(req.Body)
		body = string(b)
		sse(w, chunk("ok"), finish("stop"))
	}))
	defer srv.Close()
	if err := Ask(context.Background(), endpointAgent(srv.URL), r, io.Discard); err != nil {
		t.Fatal(err)
	}
	msg, _ := json.Marshal([]Message{{Role: "user", Content: want}})
	if !strings.Contains(body, `"messages":`+string(msg)+`,"stream":true`) {
		t.Errorf("body = %s", body)
	}
}

func TestEndpointInput(t *testing.T) {
	var body []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ = io.ReadAll(req.Body)
		sse(w, chunk("ok"), finish("stop"))
	}))
	defer srv.Close()
	if err := Ask(context.Background(), endpointAgent(srv.URL), importReq(testImage), io.Discard); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Messages []struct {
			Role    string `json:"role"`
			Content []struct {
				Type     string `json:"type"`
				Text     string `json:"text"`
				ImageURL struct {
					URL string `json:"url"`
				} `json:"image_url"`
			} `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	c := got.Messages[0].Content
	want := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(testImage.Data)
	if len(c) != 2 || c[0].Type != "text" || c[0].Text != "Read the recipe." || c[1].Type != "image_url" || c[1].ImageURL.URL != want {
		t.Errorf("content = %+v", c)
	}
}

func TestLoopbackOnly(t *testing.T) {
	a := Agent{ID: "far", Endpoint: "http://192.0.2.1:8080"}
	if err := Ask(context.Background(), a, importReq(testImage), io.Discard); err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Errorf("err = %v", err)
	}
}

func TestTakesImages(t *testing.T) {
	run := Agent{ID: "r", Run: []string{"x"}, Found: "/bin/x"}
	if run.TakesImages() || !(Agent{Preset: PresetClaude}).TakesImages() || !(Agent{Endpoint: "http://127.0.0.1:1"}).TakesImages() {
		t.Error("TakesImages")
	}
	if err := Ask(context.Background(), run, importReq(testImage), io.Discard); err == nil ||
		err.Error() != "This agent gets text only. Choose another agent for photos." {
		t.Errorf("err = %v", err)
	}
}

func TestImportLimits(t *testing.T) {
	if _, err := Prompt(Request{Action: ActionImport}); err == nil {
		t.Error("an empty import has nothing to send")
	}
	if _, err := Prompt(Request{Action: ActionImport, Text: strings.Repeat("x", MaxImportPrompt+1)}); err == nil {
		t.Error("too long")
	}
}

func TestImagePermission(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)
	a := Agent{ID: "c", Run: []string{"claude"}, Found: "/bin/claude", Preset: PresetClaude}
	// A file from before images were a thing keeps its permissions.
	old := `{"version":1,"allowed":{"c":"` + fingerprint(a) + `"}}`
	if err := os.WriteFile(StorePath(dir), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if !s.Allowed(a) || s.AllowedImages(a) {
		t.Fatal("text permission must not cover photos")
	}
	if err := s.AllowImages(a); err != nil {
		t.Fatal(err)
	}
	if !s.Allowed(a) || !s.AllowedImages(a) {
		t.Fatal("both")
	}
	b := a
	b.Run = []string{"claude", "--other"}
	if s.AllowedImages(b) {
		t.Error("another command asks again")
	}
	if err := s.Forget("c"); err != nil {
		t.Fatal(err)
	}
	if s.Allowed(a) || s.AllowedImages(a) {
		t.Error("Forget takes both back")
	}
	if err := s.AllowImages(a); err != nil {
		t.Fatal(err)
	}
	if s.Allowed(a) {
		t.Error("the photo permission does not give the text permission")
	}
}
