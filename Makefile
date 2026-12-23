PREFIX ?= $(HOME)/.local
SKILL ?= $(HOME)/.claude/skills/tldp

install:
	mkdir -p "$(PREFIX)/bin"
	go build -trimpath -ldflags "-s -w" -o tldp .
	install -m 755 tldp "$(PREFIX)/bin/tldp.new"
	mv "$(PREFIX)/bin/tldp.new" "$(PREFIX)/bin/tldp"
	if [ -d "$(HOME)/.claude" ]; then mkdir -p "$(SKILL)" && cp SKILL.md "$(SKILL)/SKILL.md"; fi

test:
	go test ./...

.PHONY: install test
