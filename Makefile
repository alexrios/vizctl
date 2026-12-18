.PHONY: build test lint install install-skills

SKILLS := viz-arch viz-chart viz-table draw-excalidraw draw-excalidraw-pt-br

build:
	@mkdir -p bin
	go build -o bin/vizctl ./cmd/vizctl

test:
	go test -race -count=1 ./...

lint:
	@files="$$(gofmt -l .)"; \
	if [ -n "$$files" ]; then \
		echo "GOFMT FAIL"; \
		echo "$$files"; \
		exit 1; \
	fi
	go vet ./...
	@echo "LINT OK"

install: build
	@mkdir -p "$(HOME)/.local/bin"
	ln -sfn "$(CURDIR)/bin/vizctl" "$(HOME)/.local/bin/vizctl"
	@echo "Installed $(HOME)/.local/bin/vizctl -> $(CURDIR)/bin/vizctl"

install-skills:
	@mkdir -p "$(HOME)/.agents/skills" "$(HOME)/.claude/skills" "$(HOME)/.gemini/config/skills"
	@for s in $(SKILLS); do \
		ln -sfn "$(CURDIR)/skills/$$s" "$(HOME)/.agents/skills/$$s"; \
	done
	@for s in viz-arch viz-chart viz-table; do \
		ln -sfn "$(HOME)/.agents/skills/$$s" "$(HOME)/.claude/skills/$$s"; \
	done
	@ln -sfn "$(HOME)/.agents/skills/viz-arch" "$(HOME)/.gemini/config/skills/viz-arch"
	@ln -sfn "$(CURDIR)/skills/draw-excalidraw" "$(HOME)/.gemini/config/skills/draw-excalidraw"
	@ln -sfn "$(CURDIR)/skills/draw-excalidraw-pt-br" "$(HOME)/.gemini/config/skills/draw-excalidraw-pt-br"
	@echo "Installed skills from $(CURDIR)/skills"
