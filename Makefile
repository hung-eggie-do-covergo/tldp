PREFIX ?= $(HOME)/.local
SKILL ?= $(HOME)/.claude/skills/tldp
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
BUILD = CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)"

install:
	mkdir -p "$(PREFIX)/bin"
	$(BUILD) -o tldp .
	install -m 755 tldp "$(PREFIX)/bin/tldp.new"
	mv "$(PREFIX)/bin/tldp.new" "$(PREFIX)/bin/tldp"
	if [ -d "$(HOME)/.claude" ]; then mkdir -p "$(SKILL)" && cp SKILL.md "$(SKILL)/SKILL.md"; fi

# One archive per system, and their checksums, in dist/.
dist:
	rm -rf dist && mkdir dist
	set -e; { printf 'tldp contains the following software.\n\n=== Go\n\n'; cat "$$(go env GOROOT)/LICENSE"; \
		go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' . | sort -u > dist/modules; \
		while read -r name dir; do printf '\n=== %s\n\n' "$$name"; cat "$$dir/LICENSE"; done < dist/modules; } > dist/THIRD_PARTY_LICENSES; rm dist/modules
	set -e; for t in darwin-arm64 darwin-amd64 linux-arm64 linux-amd64; do \
		mkdir dist/$$t; \
		GOOS=$${t%-*} GOARCH=$${t#*-} $(BUILD) -o dist/$$t/tldp .; \
		cp SKILL.md LICENSE NOTICE README.md dist/THIRD_PARTY_LICENSES dist/$$t; \
		tar -czf dist/tldp-$$t.tar.gz -C dist/$$t tldp SKILL.md LICENSE NOTICE THIRD_PARTY_LICENSES README.md; \
		rm -r dist/$$t; \
	done; rm dist/THIRD_PARTY_LICENSES
	cd dist && if command -v sha256sum >/dev/null; then sha256sum *.tar.gz; else shasum -a 256 *.tar.gz; fi > checksums.txt

test:
	go test ./...

.PHONY: install dist test
