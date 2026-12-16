package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/zenmark-org/zenmd/engine/agents"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/session"
	"github.com/zenmark-org/zenmd/kit/desktop"
)

// The agents (ui/selection-menu, phase 2): the calls the selection menu's Explain, Fix and Ask and Settings › Agents make.
// Zenmark runs a command-line agent the user has installed (engine/agents); it never talks to a model and keeps no key.
// The permission is checked here, in Go, not only by the dialog: an agent that was not allowed (or whose command changed)
// is not started, whatever the frontend says. What is selected, asked or answered is never logged: only sizes and outcomes.

// AgentInfo is an agent of config.yml as Settings and the first-use dialog show it.
type AgentInfo struct {
	ID      string `json:"id"`
	Command string `json:"command"` // the program's full path, its arguments and the names of its env:; for a server, its address and model
	Found   bool   `json:"found"`   // the program is there; for a server, it answers (GET /v1/models, 2 s)
	Default bool   `json:"default"`
	Allowed bool   `json:"allowed"` // the user allowed exactly this command
	Preset  bool   `json:"preset"`  // a preset, which Zenmark starts with its tools off
	// Phase 2c: what kind of agent it is, and for a model server on this Mac its address and model ("" for the server's own).
	Kind     string `json:"kind"` // "preset", "run" or "endpoint"
	Endpoint string `json:"endpoint,omitempty"`
	Model    string `json:"model,omitempty"`
	// MaxTokens is the most tokens a model server is asked for (behaviour 91); 0 for the other kinds.
	MaxTokens int `json:"maxTokens,omitempty"`
}

// AgentOutput is the payload of the agent:output event: a piece of an answer, and one last event with Done set (and the
// message of a failure in Error).
type AgentOutput struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	Done  bool   `json:"done"`
	Error string `json:"error"`
}

// agentRuns are the agents that are running: each stops with its cancel, and quitting waits for them.
type agentRuns struct {
	mu     sync.Mutex
	next   int
	cancel map[string]context.CancelFunc
	wg     sync.WaitGroup
	closed bool
}

func (r *agentRuns) start(parent context.Context) (id string, ctx context.Context, ok bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return "", nil, false
	}
	r.next++
	id = fmt.Sprintf("agent-%d", r.next)
	ctx, cancel := context.WithCancel(parent)
	if r.cancel == nil {
		r.cancel = map[string]context.CancelFunc{}
	}
	r.cancel[id] = cancel
	r.wg.Add(1)
	return id, ctx, true
}

func (r *agentRuns) done(id string) {
	r.mu.Lock()
	if c := r.cancel[id]; c != nil {
		c()
	}
	delete(r.cancel, id)
	r.mu.Unlock()
	r.wg.Done()
}

func (r *agentRuns) stop(id string) {
	r.mu.Lock()
	c := r.cancel[id]
	r.mu.Unlock()
	if c != nil {
		c()
	}
}

// stopAll stops every agent and waits a little for them to end: the app is closing.
func (r *agentRuns) stopAll() {
	r.mu.Lock()
	r.closed = true
	for _, c := range r.cancel {
		c()
	}
	r.mu.Unlock()
	over := make(chan struct{})
	go func() { r.wg.Wait(); close(over) }()
	select {
	case <-over:
	case <-time.After(5 * time.Second):
	}
}

// agentSettings is what the agent calls read: config.yml read again each time, so a command edited by hand applies at once.
func (z *Zen) agentSettings() (*config.Config, *agents.Store, error) {
	if z.globalPath == "" {
		return config.Default(), nil, errors.New("Zenmark has no settings folder here, so no agent can be set up.")
	}
	return config.Load(z.globalPath, ""), agents.NewStore(filepath.Dir(z.globalPath)), nil
}

// agentByID is the agent id ("" is the default one). The message never repeats the id.
func (z *Zen) agentByID(id string) (agents.Agent, *config.Config, *agents.Store, error) {
	cfg, store, err := z.agentSettings()
	if err != nil {
		return agents.Agent{}, nil, nil, err
	}
	list, err := agents.List(cfg)
	if err != nil {
		return agents.Agent{}, nil, nil, err
	}
	if len(list) == 0 {
		return agents.Agent{}, nil, nil, errors.New("No agents are set up. Add one under agents: in config.yml.")
	}
	a, err := agents.Pick(cfg, id)
	if err != nil {
		return agents.Agent{}, nil, nil, errors.New("This agent is not in config.yml.")
	}
	return a, cfg, store, nil
}

// Agents lists the agents of config.yml with whether each program was found and whether it is allowed.
func (z *Zen) Agents() (out []AgentInfo, err error) {
	defer z.logCall("Agents", &err)
	if err := requireFeature("agents"); err != nil {
		return nil, err
	}
	cfg, store, err := z.agentSettings()
	if err != nil {
		return []AgentInfo{}, nil
	}
	list, err := agents.List(cfg)
	if err != nil {
		return nil, err
	}
	def := ""
	if len(list) > 0 {
		if a, err := agents.Pick(cfg, ""); err == nil {
			def = a.ID
		}
	}
	out = make([]AgentInfo, len(list))
	var wg sync.WaitGroup
	for i, a := range list {
		out[i] = AgentInfo{ID: a.ID, Command: a.Command(), Found: a.Found != "", Default: a.ID == def, Allowed: store.Allowed(a), Preset: a.Preset != "",
			Kind: a.Kind(), Endpoint: a.Endpoint, Model: a.Model}
		if a.Endpoint != "" {
			out[i].MaxTokens = a.Limit()
		}
		if a.Endpoint != "" { // a server has no program to find: "found" is whether it answers, asked of all of them at once
			wg.Add(1)
			go func() {
				defer wg.Done()
				out[i].Found = agents.CheckServer(context.Background(), a)
			}()
		}
	}
	wg.Wait()
	return out, nil
}

// assist adds what an Edit or an Insert needs from the open folder (ui/selection-menu, phase 2f): the syntax guide of the
// plugins switched on for the page, and the facts, the problems in the target and the folder's pages. The page is r.Path,
// its text r.Page (or, for an edit of the whole page, r.Text). A request without a path, or a folder that cannot say, gets
// neither: the prompt is then as phase 2e made it. The frontend cannot give a guide or facts itself (they are not in the
// request's JSON).
func (z *Zen) assist(r *agents.Request) {
	r.Guide, r.Facts = nil, nil
	if (r.Action != agents.ActionEdit && r.Action != agents.ActionInsert) || r.Path == "" {
		return
	}
	content := r.Page
	if content == "" && r.Whole {
		content = r.Text
	}
	r.Guide = z.s.AssistPlugins(r.Path, content)
	if f, err := z.s.AssistFacts(r.Path, content, r.From, r.To); err == nil {
		r.Facts = &f
	}
}

// AgentPrompt is the exact text that AskAgent sends for r: the first-use dialog shows it, guide and facts included.
func (z *Zen) AgentPrompt(r agents.Request) (p string, err error) {
	defer z.logCall("AgentPrompt", &err)
	if err := requireFeature("agents"); err != nil {
		return "", err
	}
	z.assist(&r)
	return agents.Prompt(r)
}

// AssistCheck is the check of an answer before it is accepted (behaviour 77): the problems the page would have with the
// answer in place (after) that it has not now (before), and how many it fixes. Both are the unsaved text of the page at
// path. An error means nothing can be said, and the panel shows nothing.
func (z *Zen) AssistCheck(path, before, after string) (r session.AssistCheckResult, err error) {
	defer z.logCall("AssistCheck", &err)
	if err := requireFeature("agents"); err != nil {
		return session.AssistCheckResult{}, err
	}
	return z.s.AssistCheck(path, before, after)
}

// AllowAgent remembers that the user allows the agent, as it is now (its program, arguments and env:), to receive text.
func (z *Zen) AllowAgent(id string) (err error) {
	defer z.logCall("AllowAgent", &err)
	if err := requireFeature("agents"); err != nil {
		return err
	}
	if id == "" {
		return errors.New("Choose an agent.")
	}
	a, _, store, err := z.agentByID(id)
	if err != nil {
		return err
	}
	if err := store.Allow(a); err != nil {
		return err
	}
	z.agentsChanged()
	return nil
}

// ForgetAgent takes the permission of the agent back: it asks again the next time.
func (z *Zen) ForgetAgent(id string) (err error) {
	defer z.logCall("ForgetAgent", &err)
	if err := requireFeature("agents"); err != nil {
		return err
	}
	_, _, store, err := z.agentByID(id)
	if err != nil {
		return err
	}
	if err := store.Forget(id); err != nil {
		return err
	}
	z.agentsChanged()
	return nil
}

// SetDefaultAgent writes agents.default in config.yml (only that line changes).
func (z *Zen) SetDefaultAgent(id string) (err error) {
	defer z.logCall("SetDefaultAgent", &err)
	if err := requireFeature("agents"); err != nil {
		return err
	}
	if err := requireFeature("editor"); err != nil {
		return err
	}
	if id == "" {
		return errors.New("Choose an agent.")
	}
	if _, _, _, err := z.agentByID(id); err != nil {
		return err
	}
	src, err := os.ReadFile(z.globalPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("config.yml could not be read.")
	}
	out, err := config.SetAgentDefault(src, id)
	if err != nil {
		return err
	}
	if string(out) != string(src) {
		if err := config.WriteAtomic(z.globalPath, out, 0o644); err != nil {
			return err
		}
	}
	z.agentsChanged()
	return nil
}

// EventAgentsChanged (no payload) follows Use as Default, Allow and Forget: every window reads the agents again, so the
// Agent panel follows a new default at once.
const EventAgentsChanged = "agents:changed"

func (z *Zen) agentsChanged() {
	if z.events != nil {
		z.events.Emit(EventAgentsChanged, nil)
	}
}

// AskAgent starts the agent (agent "" is the default) on r and returns the id of the request at once. The answer comes as
// agent:output events, the last with done set; nothing is replaced or written by it. An agent that was not allowed, or
// whose command changed since, is refused with an error that holds agents.NotAllowed, and nothing is started.
func (z *Zen) AskAgent(agent string, r agents.Request) (id string, err error) {
	defer z.logCall("AskAgent", &err)
	if err := requireFeature("agents"); err != nil {
		return "", err
	}
	a, _, store, err := z.agentByID(agent)
	if err != nil {
		return "", err
	}
	if !a.Usable() {
		return "", fmt.Errorf("The program of the agent %q was not found. Install it, or give its full path in config.yml.", a.ID)
	}
	if !store.Allowed(a) {
		return "", fmt.Errorf("%w: %s", agents.ErrNotAllowed, a.ID)
	}
	z.assist(&r)
	if _, err := agents.Prompt(r); err != nil {
		return "", err
	}
	id, ctx, ok := z.agentRuns.start(context.Background())
	if !ok {
		return "", errors.New("Zenmark is closing.")
	}
	limits := z.agentLimits
	go func() {
		defer z.agentRuns.done(id)
		start := time.Now()
		w := &agentWriter{z: z, id: id}
		err := agents.AskWith(ctx, a, r, w, limits)
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		z.emitAgent(AgentOutput{ID: id, Done: true, Error: msg})
		// Only sizes and the outcome: never the text, the question, the answer or what the agent said.
		desktop.LogApp(slog.LevelInfo, "agent finished", "agent", a.ID, "action", r.Action, "outcome", agentOutcome(err),
			"selected", utf8.RuneCountInString(r.Text), "page", utf8.RuneCountInString(r.Page), "turns", len(r.History), "answer", w.n, "ms", time.Since(start).Milliseconds())
	}()
	return id, nil
}

func agentOutcome(err error) string {
	var f *agents.Failure
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, agents.ErrCancelled):
		return "cancelled"
	case errors.Is(err, agents.ErrSilent):
		return "silent"
	case errors.Is(err, agents.ErrTooLong):
		return "too long"
	case errors.As(err, &f):
		return "failed"
	}
	return "refused"
}

// CancelAgent stops the agent of request id and the programs it started. A request that is over is not an error.
func (z *Zen) CancelAgent(id string) error {
	z.agentRuns.stop(id)
	return nil
}

func (z *Zen) emitAgent(o AgentOutput) {
	if z.events != nil {
		z.events.Emit("agent:output", o)
	}
}

// agentWriter sends each piece of an answer as an event.
type agentWriter struct {
	z  *Zen
	id string
	n  int
}

func (w *agentWriter) Write(p []byte) (int, error) {
	w.n += len(p)
	w.z.emitAgent(AgentOutput{ID: w.id, Text: string(p)})
	return len(p), nil
}
