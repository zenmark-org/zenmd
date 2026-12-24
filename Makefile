# Only what must work before Task is installed. Everything else is in Taskfile.yml (task --list).
.PHONY: setup
setup: ## Install the tools that build Zenmark (Wails CLI, Task, frontend packages)
	@sh build/setup.sh
