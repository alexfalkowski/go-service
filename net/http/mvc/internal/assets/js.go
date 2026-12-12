package assets

import (
	"fmt"
	"path"

	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/evanw/esbuild/pkg/api"
)

// esbuild includes the namespace in bundle comments, so it affects fingerprints.
const javaScriptNamespace = "Wh"

func bundleJavaScript(fsys io.FS, entryPoint string) ([]byte, error) {
	if entryPoint == "." || !io.ValidPath(entryPoint) {
		return nil, fmt.Errorf("invalid JavaScript entry point %q", entryPoint)
	}

	result := api.Build(api.BuildOptions{
		// The plugin maps this fixed input to the app path before loading. This
		// keeps esbuild from treating an app path as a host filesystem glob.
		EntryPoints: []string{"entry"},
		Bundle:      true,
		Format:      api.FormatIIFE,
		Banner:      map[string]string{"js": `"use strict";`},
		Supported:   map[string]bool{"import-assertions": false},
		LogLevel:    api.LogLevelSilent,
		LogOverride: map[string]api.LogLevel{
			"assert-to-with":             api.LogLevelError,
			"empty-import-meta":          api.LogLevelError,
			"unsupported-dynamic-import": api.LogLevelError,
			"unsupported-require-call":   api.LogLevelError,
		},
		Plugins: []api.Plugin{embeddedJavaScript(fsys, entryPoint)},
	})
	if len(result.Errors) != 0 {
		messages := api.FormatMessages(result.Errors, api.FormatMessagesOptions{Kind: api.ErrorMessage})
		return nil, fmt.Errorf("bundle JavaScript from %q: %s", entryPoint, strings.TrimSpace(strings.Join("", messages...)))
	}
	if len(result.OutputFiles) != 1 {
		return nil, fmt.Errorf("bundle JavaScript from %q: expected one output file, got %d", entryPoint, len(result.OutputFiles))
	}

	return result.OutputFiles[0].Contents, nil
}

func embeddedJavaScript(fsys io.FS, entryPoint string) api.Plugin {
	return api.Plugin{
		Name: javaScriptNamespace,
		Setup: func(build api.PluginBuild) {
			build.OnResolve(api.OnResolveOptions{Filter: ".*"}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
				return resolveJavaScriptModule(entryPoint, args)
			})
			build.OnLoad(api.OnLoadOptions{Filter: ".*"}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
				if args.Namespace != javaScriptNamespace {
					return api.OnLoadResult{}, errors.New("JavaScript modules must come from the application filesystem")
				}
				return loadJavaScriptModule(fsys, args.Path, build.InitialOptions.LogOverride)
			})
		},
	}
}

func resolveJavaScriptModule(entryPoint string, args api.OnResolveArgs) (api.OnResolveResult, error) {
	if args.Kind == api.ResolveEntryPoint {
		return api.OnResolveResult{Path: entryPoint, Namespace: javaScriptNamespace}, nil
	}
	if len(args.With) != 0 {
		return api.OnResolveResult{}, fmt.Errorf("JavaScript import attributes are unsupported for %q", args.Path)
	}
	if !strings.HasPrefix(args.Path, "./") && !strings.HasPrefix(args.Path, "../") {
		return api.OnResolveResult{}, fmt.Errorf("JavaScript module import %q must be relative", args.Path)
	}

	name := path.Join(path.Dir(args.Importer), args.Path)
	if name == "." || !io.ValidPath(name) {
		return api.OnResolveResult{}, fmt.Errorf("invalid JavaScript module path %q", name)
	}
	return api.OnResolveResult{Path: name, Namespace: javaScriptNamespace}, nil
}

func loadJavaScriptModule(fsys io.FS, name string, logOverride map[string]api.LogLevel) (api.OnLoadResult, error) {
	data, err := io.ReadFile(fsys, name)
	if err != nil {
		return api.OnLoadResult{}, err
	}

	// Even a file with no declarations is an ES module with a known set of exports.
	source := bytes.String(data) + "\nexport {};\n"

	// Transform parses a single input without resolving imports. Reject computed
	// dependencies here, before Build can expand them as filesystem globs.
	check := api.Transform(source, api.TransformOptions{
		Sourcefile:  name,
		Loader:      api.LoaderJS,
		Format:      api.FormatIIFE,
		LogLevel:    api.LogLevelSilent,
		LogOverride: logOverride,
	})
	return api.OnLoadResult{Contents: &source, Loader: api.LoaderJS, Errors: check.Errors}, nil
}
