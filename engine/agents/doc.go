// Package agents runs the command-line agents the user has installed (ui/selection-menu, phase 2): Explain, Fix and Ask
// on selected text. Zenmark does not talk to a model and keeps no key. It starts the agent's program with an argument
// list (never a shell), gives it the prompt on standard input, and reads what it prints.
//
// The package is headless: it imports no UI and no Wails, and both the app and `zenmd ask` call it. It owns
//
//   - the agents of config.yml (List, Pick) and finding their programs (Find),
//   - the prompts (Prompt),
//   - the process: its own process group, an empty temporary working directory, a small environment, limits on silence
//     and size, and the reading of the claude preset's JSON lines (Ask),
//   - the permission to run an agent (Store).
//
// What is selected, asked or answered is never logged here.
package agents
