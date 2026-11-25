// Command assets bundles web/ts and web/css into internal/web/static/dist.
// Run it from the repository root (make check does).
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/evanw/esbuild/pkg/api"
)

const outDir = "internal/web/static/dist"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "assets:", err)
		os.Exit(1)
	}
}

func run() error {
	if err := clean(); err != nil {
		return err
	}
	res := api.Build(api.BuildOptions{
		EntryPointsAdvanced: []api.EntryPoint{
			{InputPath: "web/ts/form.ts", OutputPath: "form"},
			{InputPath: "web/ts/scan.ts", OutputPath: "scan"},
			{InputPath: "web/ts/camera.ts", OutputPath: "camera"},
			{InputPath: "web/ts/cellar.ts", OutputPath: "cellar"},
			{InputPath: "web/ts/map.ts", OutputPath: "map"},
			{InputPath: "web/css/cellar.css", OutputPath: "cellar"},
			{InputPath: "web/css/map.css", OutputPath: "map"},
			{InputPath: "web/css/app.css", OutputPath: "app"},
			{InputPath: "web/css/form.css", OutputPath: "form-libs"},
			{InputPath: "web/css/scan.css", OutputPath: "scan"},
		},
		Outdir:            outDir,
		Bundle:            true,
		Format:            api.FormatESModule, // MapLibre finds its worker relative to the script URL
		Target:            api.ES2020,
		MinifyWhitespace:  true,
		MinifySyntax:      true,
		MinifyIdentifiers: true,
		Sourcemap:         api.SourceMapNone,
		Write:             true,
		LogLevel:          api.LogLevelWarning,
	})
	if len(res.Errors) > 0 {
		for _, m := range api.FormatMessages(res.Errors, api.FormatMessagesOptions{Kind: api.ErrorMessage}) {
			fmt.Fprint(os.Stderr, m)
		}
		return fmt.Errorf("%d build errors", len(res.Errors))
	}
	return copyWorker()
}

// copyWorker copies MapLibre's worker modules next to the page bundles.
func copyWorker() error {
	src := "node_modules/maplibre-gl/dist"
	files, err := filepath.Glob(filepath.Join(src, "maplibre-gl-*.mjs"))
	if err != nil {
		return err
	}
	copied := 0
	for _, f := range files {
		if strings.Contains(f, "-dev") {
			continue
		}
		copied++
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(outDir, filepath.Base(f)), b, 0o644); err != nil {
			return err
		}
	}
	if copied == 0 {
		return fmt.Errorf("no MapLibre worker modules found in %s (run npm ci)", src)
	}
	return nil
}

// clean empties the output folder except .keep, so stale files are not embedded.
func clean() error {
	entries, err := os.ReadDir(outDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Name() == ".keep" {
			continue
		}
		if err := os.RemoveAll(filepath.Join(outDir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}
