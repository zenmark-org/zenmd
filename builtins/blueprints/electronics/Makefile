# Targets for this project. `make` lists them.
# It needs zenmd, lini (diagrams) and, for pictures only, Blender. Each is found on the PATH or in its usual
# macOS place; set ZENMD, LINI or BLENDER to use another.

ZENMD   ?= $(firstword $(shell command -v zenmd 2>/dev/null) $(wildcard /Applications/Zenmark.app/Contents/MacOS/zenmd $(HOME)/.local/bin/zenmd))
LINI    ?= $(firstword $(shell command -v lini 2>/dev/null) $(wildcard $(HOME)/.cargo/bin/lini /opt/homebrew/bin/lini /usr/local/bin/lini))
BLENDER ?= $(firstword $(shell command -v blender 2>/dev/null) $(wildcard /Applications/Blender.app/Contents/MacOS/Blender))

NEED_ZENMD = test -n "$(ZENMD)" || { echo "zenmd is missing: install Zenmark and put its zenmd command on the PATH"; exit 1; }
NEED_LINI = test -n "$(LINI)" || { echo "lini is missing: install the lini tool and put it on the PATH"; exit 1; }
NEED_BLENDER = test -n "$(BLENDER)" || { echo "Blender is missing: install it yourself (version 4 or later); nothing here downloads it"; exit 1; }

LAYOUTS = $(wildcard hardware/breadboard/*.breadboard.yml)
RENDERS = $(basename $(notdir $(wildcard renders/*.py)))
SIZE ?= 1200
SAMPLES ?= 64

# A script named cover-* or manual-* makes a page picture; any other is named by the part's bom id.
out = $(if $(filter cover-% manual-%,$(1)),docs/public/assets/photos,docs/public/assets/parts)/$(1).png

.DEFAULT_GOAL := help
.PHONY: help check drawings parts renders site pdf

help:
	@echo "make check            check the docs, links and diagrams"
	@echo "make drawings         draw the breadboards as SVG files"
	@echo "make parts            print the parts list"
	@echo "make renders          make every picture with Blender"
	@echo "make renders/<name>   make one picture (renders/<name>.py)"
	@echo "make site             build the website in exports/html"
	@echo "make pdf              build the PDF in exports/"

# docs/public is checked again on its own: it must not link outside itself.
# zenmd only warns about a broken link; here it stops the check.
check:
	@$(NEED_ZENMD)
	@for d in . docs/public; do \
	  echo "docs: $$d"; out="$$("$(ZENMD)" check $$d)" || { echo "$$out"; exit 1; }; echo "$$out"; \
	  case "$$out" in *"broken link"*|*"broken image"*) exit 1;; esac; \
	done
	@$(NEED_LINI)
	@for f in docs/public/assets/diagrams/*.lini; do [ -e "$$f" ] || continue; "$(LINI)" --check --strict "$$f" || exit 1; done; echo "diagrams ok"

drawings:
	@$(NEED_ZENMD)
	$(if $(LAYOUTS),"$(ZENMD)" breadboard draw --pages $(LAYOUTS) -o docs/public/assets/breadboards,@echo "no layouts in hardware/breadboard yet")

parts:
	@$(NEED_ZENMD)
	@"$(ZENMD)" parts

renders: $(addprefix renders/,$(RENDERS))
	@$(if $(RENDERS),true,echo "no scripts in renders/ yet")

# Keep each render under 2 minutes; make renders/<name> SAMPLES=16 for a draft.
renders/%:
	@$(NEED_BLENDER)
	"$(BLENDER)" --background --factory-startup --python-exit-code 1 --python renders/$*.py -- --out $(call out,$*) --size $(SIZE) --samples $(SAMPLES)

site:
	@$(NEED_ZENMD)
	"$(ZENMD)" export site -o exports/html .

pdf:
	@$(NEED_ZENMD)
	@mkdir -p exports
	"$(ZENMD)" export pdf -o exports/project.pdf .
