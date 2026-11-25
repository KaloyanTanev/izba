.PHONY: check generate assets run test e2e screens

# Code generators, run at pinned versions so they stay out of go.mod. templ's
# version follows the runtime library in go.mod.
TEMPL = go run github.com/a-h/templ/cmd/templ@$(shell go list -m -f '{{.Version}}' github.com/a-h/templ)
SQLC = go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1

# The generated *_templ.go and internal/db/q files are committed, so a plain
# build needs neither generator.
generate:
	$(TEMPL) generate
	$(SQLC) generate

# Bundles web/ts and web/css into internal/web/static/dist (needs `npm ci` once).
assets:
	go run ./cmd/assets

test:
	go test ./...

run: assets
	go run ./cmd/izba serve

check: generate assets
	go vet ./...
	go test ./...
	npx biome check web/ts

# Browser tests: Playwright drives Chromium against `serve --fake-scan` on a
# temporary data dir. Needs `npm ci` and, once, `npx playwright install chromium`.
# Not part of `make check`.
e2e: assets
	npx playwright test

# Seeds a throwaway app (--fake-scan, temp data dir) and screenshots every page
# into screens/ (git-ignored) at iPhone 13, iPhone SE and 1400x900 desktop.
# SCREENS_TILES=1 loads the real map tiles, as for the README's docs/*.png.
# Needs `npx playwright install chromium webkit` once.
screens: assets
	npx playwright test -c e2e/screens.config.ts
