package mvc_test

import (
	"crypto/sha256"
	"fmt"
	"html/template"
	"net/http/httptest"
	"strconv"
	"testing"
	"testing/fstest"

	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
	"github.com/alexfalkowski/go-service/v3/net/http/status"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/stretchr/testify/require"
)

func TestNewServerAppliesAssetAuthenticationOptions(t *testing.T) {
	for _, scenario := range []struct {
		name    string
		options []mvc.StaticOption
		kind    http.AuthKind
	}{
		{name: "default policy"},
		{name: "restore default", options: []mvc.StaticOption{mvc.WithStaticAuth(http.AuthNone), mvc.WithStaticAuth(http.AuthDefault)}, kind: http.AuthDefault},
		{name: "unauthenticated", options: []mvc.StaticOption{mvc.WithStaticAuth(http.AuthNone)}, kind: http.AuthNone},
		{name: "authenticated", options: []mvc.StaticOption{mvc.WithStaticAuth(http.AuthJWT)}, kind: http.AuthJWT},
		{name: "last kind", options: []mvc.StaticOption{mvc.WithStaticAuth(http.AuthJWT), mvc.WithStaticAuth(http.AuthPaseto)}, kind: http.AuthPaseto},
		{name: "clear kind", options: []mvc.StaticOption{mvc.WithStaticAuth(http.AuthJWT), mvc.WithStaticAuth(http.AuthNone)}, kind: http.AuthNone},
		{name: "clear exemption", options: []mvc.StaticOption{mvc.WithStaticAuth(http.AuthNone), mvc.WithStaticAuth(http.AuthOpaque)}, kind: http.AuthOpaque},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			assets, err := mvc.NewAssets(test.FileSystem, "/assets", []mvc.Asset{
				{Name: "robots.txt", File: "static/robots.txt"},
			}, scenario.options...)
			require.NoError(t, err)

			mux := http.NewServeMux()
			policy := http.NewRoutePolicy()
			mvc.NewServer(mvc.ServerParams{
				Router:      http.NewRouter(mux, policy),
				FunctionMap: template.FuncMap{},
				FileSystem:  test.FileSystem,
				Pool:        test.Pool,
				Layout:      test.Layout,
				Assets:      assets,
			})

			req, res := serveGet(t.Context(), mux, "/assets/robots.txt")
			require.Equal(t, http.StatusOK, res.Code)
			require.Equal(t, scenario.kind, policy.AuthKind(req))
			require.Empty(t, res.Header().Get("Cache-Control"))
		})
	}
}

func TestStaticAssetsServeFingerprintedCSSAndJavaScript(t *testing.T) {
	const cacheControl = "public, max-age=60"

	files := assetTestFiles()
	assets, err := mvc.NewAssets(files, "/assets", []mvc.Asset{
		{Name: "logs.js", Manifest: "scripts/logs.tmpl"},
		{Name: "logs.css", Manifest: "styles/logs.tmpl"},
		{Name: "print.css", File: "styles/base.css"},
		{Name: "site.js", EntryPoint: "assets/scripts/site.js"},
		{Name: "reports.js", EntryPoint: "reports/entry.js"},
	}, mvc.WithStaticAuth(http.AuthNone), mvc.WithStaticCacheControl(cacheControl))
	require.NoError(t, err)

	mux := http.NewServeMux()
	policy := http.NewRoutePolicy()
	server := mvc.NewServer(mvc.ServerParams{
		Router:      http.NewRouter(mux, policy),
		FunctionMap: template.FuncMap{},
		FileSystem:  files,
		Pool:        test.Pool,
		Layout:      mvc.NewLayout("layout.tmpl", "layout.tmpl"),
		Assets:      assets,
	})
	view := server.NewFullView("page.tmpl")
	require.True(t, server.Get("/logs", mvc.Action[test.Page]{
		Handle: func(_ context.Context) (*mvc.View, *test.Page, error) {
			return view, nil, nil
		},
	}))

	// Requests should use the startup snapshot even if the source changes.
	files["styles/base.css"].Data[0] = 'B'
	files["scripts/label.js"].Data = []byte(`export const label = "changed";`)

	_, page := serveGet(t.Context(), mux, "/logs")
	require.Equal(t, http.StatusOK, page.Code, "rendering the asset URLs")
	test.RequireResponseBodyContains(t, page, "<style>p { color: red; }\n</style>")

	for _, scenario := range []struct {
		name, content, contentType string
		bundled                    bool
	}{
		{"logs.js", "const label = '{{ready}}';\nconsole.log(label);\n", "javascript", false},
		{"logs.css", "p { color: red; }\np { color: blue; }\n", "text/css", false},
		{"print.css", "p { color: red; }\n", "text/css", false},
		{"site.js", `"embedded label"`, "javascript", true},
		{"reports.js", `console.log(void 0, "reports ready")`, "javascript", true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			route := "/assets/" + scenario.name
			_, res := serveGet(t.Context(), mux, route)
			require.Equal(t, http.StatusOK, res.Code)
			if scenario.bundled {
				require.True(t, strings.HasPrefix(res.Body.String(), `"use strict";`), "classic scripts must execute in strict mode")
				test.RequireResponseBodyContains(t, res, "(() => {")
				test.RequireResponseBodyContains(t, res, "console.log(")
				test.RequireResponseBodyContains(t, res, scenario.content)
				if scenario.name == "site.js" {
					test.RequireResponseBodyContains(t, res, `"lazy label"`)
					test.RequireResponseBodyNotContains(t, res, "import(")
				}
			} else {
				test.RequireResponseBody(t, res, scenario.content)
			}

			url := fmt.Sprintf("%s?v=%x", route, sha256.Sum256(res.Body.Bytes()))
			test.RequireResponseBodyContains(t, page, `="`+url+`"`)
			req, versioned := serveGet(t.Context(), mux, url)
			require.Equal(t, http.StatusOK, versioned.Code)
			test.RequireResponseBody(t, versioned, res.Body.String())
			require.Contains(t, versioned.Header().Get(http.ContentTypeKey), scenario.contentType)
			require.Equal(t, strconv.Itoa(res.Body.Len()), versioned.Header().Get(http.ContentLengthKey))
			require.Equal(t, cacheControl, versioned.Header().Get("Cache-Control"))
			require.True(t, policy.IsUnauthenticated(req))
		})
	}

	for _, path := range []string{"/assets/setup.js", "/assets/label.js", "/assets/scripts/label.js"} {
		_, fragment := serveGet(t.Context(), mux, path)
		require.Equal(t, http.StatusNotFound, fragment.Code, "unlisted fragment %s", path)
	}
}

func TestStaticAssetsRejectMismatchedVersions(t *testing.T) {
	const (
		assetPath    = "/assets/app.js"
		oldContent   = "console.log('old');"
		newContent   = "console.log('new');"
		cacheControl = "public, max-age=60"
	)

	newSnapshot := func(t *testing.T, content string) *http.ServeMux {
		t.Helper()
		files := fstest.MapFS{"app.js": &fstest.MapFile{Data: []byte(content)}}
		assets, err := mvc.NewAssets(files, "/assets", []mvc.Asset{
			{Name: "app.js", File: "app.js"},
		}, mvc.WithStaticCacheControl(cacheControl))
		require.NoError(t, err)

		mux := http.NewServeMux()
		mvc.NewServer(mvc.ServerParams{
			Router:      newTestRouter(mux),
			FunctionMap: template.FuncMap{},
			FileSystem:  files,
			Pool:        test.Pool,
			Layout:      test.Layout,
			Assets:      assets,
		})
		return mux
	}

	old, current := newSnapshot(t, oldContent), newSnapshot(t, newContent)
	version := fmt.Sprintf("%x", sha256.Sum256([]byte(newContent)))
	versionedPath := assetPath + "?v=" + version
	for _, scenario := range []struct {
		name, path, cache, body string
		mux                     *http.ServeMux
		status                  int
	}{
		{"current fingerprint", versionedPath, cacheControl, newContent, current, http.StatusOK},
		{"new fingerprint on old server", versionedPath, "no-store", "", old, http.StatusNotFound},
		{"unversioned request", assetPath + "?other=1", cacheControl, oldContent, old, http.StatusOK},
		{"empty fingerprint", assetPath + "?v=", "no-store", "", current, http.StatusNotFound},
		{"malformed fingerprint", assetPath + "?v=%ZZ", "no-store", "", current, http.StatusNotFound},
		{"multiple fingerprints", versionedPath + "&v=" + version, "no-store", "", current, http.StatusNotFound},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			_, res := serveGet(t.Context(), scenario.mux, scenario.path)
			require.Equal(t, scenario.status, res.Code)
			require.Equal(t, scenario.cache, res.Header().Get("Cache-Control"))
			test.RequireResponseBody(t, res, scenario.body)
		})
	}
}

func TestTooManyRequestsViewInlinesCSSBundle(t *testing.T) {
	files := fstest.MapFS{
		"layout.tmpl":       &fstest.MapFile{Data: []byte(`{{block "site-assets" .}}<link rel="stylesheet" href="/site.css">{{end}}<h1>{{.Error.Code}}</h1>`)},
		"error.tmpl":        &fstest.MapFile{Data: []byte(`{{define "site-assets"}}<style>{{inlineCSS "error.css"}}</style>{{end}}`)},
		"styles/error.tmpl": &fstest.MapFile{Data: []byte(`{{include "styles/base.css"}}{{include "styles/error.css"}}`)},
		"styles/base.css":   &fstest.MapFile{Data: []byte(`body{margin:0}`)},
		"styles/error.css":  &fstest.MapFile{Data: []byte(`h1::after{content:"{{literal}}"}`)},
	}
	assets, err := mvc.NewAssets(files, "/assets", []mvc.Asset{{Name: "error.css", Manifest: "styles/error.tmpl"}})
	require.NoError(t, err)
	delete(files, "styles/error.tmpl")
	delete(files, "styles/base.css")
	delete(files, "styles/error.css")

	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(http.NewServeMux()),
		FunctionMap: template.FuncMap{},
		FileSystem:  files,
		Pool:        test.Pool,
		Layout:      mvc.NewLayout("layout.tmpl", "layout.tmpl"),
		Assets:      assets,
	})
	view := server.NewFullView("error.tmpl")
	require.True(t, server.Error(http.StatusTooManyRequests, func(context.Context) (*mvc.View, *test.Page) {
		return view, nil
	}))
	handler := server.ErrorHandler(http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		require.NoError(t, status.WriteError(req.Context(), res, status.SafeError(http.StatusTooManyRequests, test.ErrInvalid)))
	}))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	req.Header.Set(http.AcceptKey, "text/html")
	res := httptest.NewRecorder()

	handler.ServeHTTP(res, req)

	require.Equal(t, http.StatusTooManyRequests, res.Code)
	test.RequireResponseBody(t, res, `<style>body{margin:0}h1::after{content:"{{literal}}"}</style><h1>429</h1>`)
}

func TestViewRejectsInvalidAssets(t *testing.T) {
	files := assetTestFiles()
	files["unsafe.css"] = &fstest.MapFile{Data: []byte(`p::after{content:"</StYle>"}`)}
	assets, err := mvc.NewAssets(files, "/assets", []mvc.Asset{
		{Name: "logs.js", Manifest: "scripts/logs.tmpl"},
		{Name: "base.css.txt", File: "styles/base.css"},
		{Name: "script.css", EntryPoint: "reports/entry.js"},
		{Name: "unsafe.css", File: "unsafe.css"},
	})
	require.NoError(t, err)

	server := mvc.NewServer(mvc.ServerParams{
		Router:      newTestRouter(http.NewServeMux()),
		FunctionMap: template.FuncMap{},
		FileSystem:  files,
		Pool:        test.Pool,
		Layout:      mvc.NewLayout("layout.tmpl", "layout.tmpl"),
		Assets:      assets,
	})
	for _, scenario := range []struct {
		name, layout, message string
	}{
		{"unknown URL", `before {{assetURL "missing.js"}}`, `unknown asset "missing.js"`},
		{"unregistered file", `<style>{{inlineCSS "styles/base.css"}}</style>`, `unknown asset "styles/base.css"`},
		{"non-CSS name", `<style>{{inlineCSS "base.css.txt"}}</style>`, `asset "base.css.txt" cannot be inlined as CSS`},
		{"JavaScript manifest", `<style>{{inlineCSS "logs.js"}}</style>`, `asset "logs.js" cannot be inlined as CSS`},
		{"JavaScript entry point", `<style>{{inlineCSS "script.css"}}</style>`, `asset "script.css" cannot be inlined as CSS`},
		{"closing style tag", `<style>{{inlineCSS "unsafe.css"}}</style>`, `asset "unsafe.css" cannot be inlined as CSS`},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			files["layout.tmpl"].Data = []byte(scenario.layout)
			view := server.NewFullView("page.tmpl")
			res := httptest.NewRecorder()
			ctx := meta.WithRequestResponse(t.Context(), nil, res)

			require.ErrorContains(t, view.Render(ctx, nil), scenario.message)
			test.RequireEmptyResponseBody(t, res)
		})
	}
}

func TestNewAssetsRejectsInvalidSources(t *testing.T) {
	files := fstest.MapFS{
		"missing.tmpl": &fstest.MapFile{Data: []byte(`{{include "missing-include.js"}}`)},
		"invalid.tmpl": &fstest.MapFile{Data: []byte(`{{include`)},
		"main.js":      &fstest.MapFile{Data: []byte("console.log('loaded');")},
		"missing.js":   &fstest.MapFile{Data: []byte(`import "./absent.js";`)},
		"invalid.js":   &fstest.MapFile{Data: []byte(`const value = ;`)},
		"bare.js":      &fstest.MapFile{Data: []byte(`import "package";`)},
		"escape.js":    &fstest.MapFile{Data: []byte(`import "../outside.js";`)},
		"undefined.js": &fstest.MapFile{Data: []byte(`import { missing } from "./main.js"; console.log(missing);`)},
		"meta.js":      &fstest.MapFile{Data: []byte(`console.log(new URL("./logo.svg", import.meta.url));`)},
		"dynamic.js":   &fstest.MapFile{Data: []byte(`import(moduleName);`)},
		"options.js":   &fstest.MapFile{Data: []byte(`import("./main.js", {});`)},
		"computed.js":  &fstest.MapFile{Data: []byte(`import("./labels/" + language + ".js");`)},
		"nested.js":    &fstest.MapFile{Data: []byte(`import "./computed.js";`)},
		"require.js":   &fstest.MapFile{Data: []byte(`require("./labels/" + language + ".js");`)},
		"attribute.js": &fstest.MapFile{Data: []byte(`import "./main.js" with {type: "json"};`)},
		"assertion.js": &fstest.MapFile{Data: []byte(`import "./main.js" assert {type: "json"};`)},
	}
	t.Run("invalid prefix", func(t *testing.T) {
		assets, err := mvc.NewAssets(files, "/assets/", nil)
		require.ErrorContains(t, err, "invalid asset prefix")
		require.Nil(t, assets)
	})

	for _, scenario := range []struct {
		name    string
		message string
		sources []mvc.Asset
		err     error
	}{
		{"missing include", "missing-include.js", []mvc.Asset{{Name: "main.js", Manifest: "missing.tmpl"}}, io.ErrNotExist},
		{"missing manifest", "absent.tmpl", []mvc.Asset{{Name: "main.js", Manifest: "absent.tmpl"}}, io.ErrNotExist},
		{"malformed template", "invalid.tmpl", []mvc.Asset{{Name: "main.js", Manifest: "invalid.tmpl"}}, nil},
		{"missing file", "missing.css", []mvc.Asset{{Name: "main.css", File: "missing.css"}}, io.ErrNotExist},
		{"no source", "expected exactly one", []mvc.Asset{{Name: "main.js"}}, nil},
		{"file and manifest", "expected exactly one", []mvc.Asset{{Name: "main.js", File: "main.js", Manifest: "invalid.tmpl"}}, nil},
		{"file and entry point", "expected exactly one", []mvc.Asset{{Name: "main.js", File: "main.js", EntryPoint: "main.js"}}, nil},
		{"manifest and entry point", "expected exactly one", []mvc.Asset{{Name: "main.js", Manifest: "invalid.tmpl", EntryPoint: "main.js"}}, nil},
		{"all sources", "expected exactly one", []mvc.Asset{{Name: "main.js", File: "main.js", Manifest: "invalid.tmpl", EntryPoint: "main.js"}}, nil},
		{"missing entry point", `open absent.js`, []mvc.Asset{{Name: "main.js", EntryPoint: "absent.js"}}, nil},
		{"invalid entry point path", `invalid JavaScript entry point "scripts/../main.js"`, []mvc.Asset{{Name: "main.js", EntryPoint: "scripts/../main.js"}}, nil},
		{"missing module", `open absent.js`, []mvc.Asset{{Name: "main.js", EntryPoint: "missing.js"}}, nil},
		{"invalid module syntax", `Unexpected ";"`, []mvc.Asset{{Name: "main.js", EntryPoint: "invalid.js"}}, nil},
		{"bare module import", `import "package" must be relative`, []mvc.Asset{{Name: "main.js", EntryPoint: "bare.js"}}, nil},
		{"module outside filesystem", `invalid JavaScript module path "../outside.js"`, []mvc.Asset{{Name: "main.js", EntryPoint: "escape.js"}}, nil},
		{"undefined import", `for import "missing"`, []mvc.Asset{{Name: "main.js", EntryPoint: "undefined.js"}}, nil},
		{"import meta URL", `"import.meta" is not available`, []mvc.Asset{{Name: "main.js", EntryPoint: "meta.js"}}, nil},
		{"runtime import", "not a string literal", []mvc.Asset{{Name: "site.js", EntryPoint: "dynamic.js"}}, nil},
		{"unbundled import options", "was not recognized", []mvc.Asset{{Name: "site.js", EntryPoint: "options.js"}}, nil},
		{"computed import in dependency", "not a string literal", []mvc.Asset{{Name: "site.js", EntryPoint: "nested.js"}}, nil},
		{"computed require", "not a string literal", []mvc.Asset{{Name: "site.js", EntryPoint: "require.js"}}, nil},
		{"import attributes", "import attributes", []mvc.Asset{{Name: "site.js", EntryPoint: "attribute.js"}}, nil},
		{"legacy import assertion", `"assert" keyword`, []mvc.Asset{{Name: "site.js", EntryPoint: "assertion.js"}}, nil},
		{"duplicate name", "duplicate asset", []mvc.Asset{{Name: "main.js", File: "main.js"}, {Name: "main.js", File: "main.js"}}, nil},
		{"route pattern", "invalid asset name", []mvc.Asset{{Name: "{file}", File: "main.js"}}, nil},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			assets, err := mvc.NewAssets(files, "/assets", scenario.sources)
			require.ErrorContains(t, err, scenario.message)
			require.ErrorContains(t, err, fmt.Sprintf("%q", scenario.sources[0].Name))
			require.Nil(t, assets)
			if scenario.err != nil {
				require.ErrorIs(t, err, scenario.err)
			}
		})
	}
}

func serveGet(ctx context.Context, mux *http.ServeMux, path string) (*http.Request, *httptest.ResponseRecorder) {
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, path, http.NoBody)
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	return req, res
}

func assetTestFiles() fstest.MapFS {
	return fstest.MapFS{
		"layout.tmpl": &fstest.MapFile{Data: []byte(`<link rel="stylesheet" href="{{assetURL "logs.css"}}">
<link rel="stylesheet" media="print" href="{{assetURL "print.css"}}">
<style>{{inlineCSS "print.css"}}</style>
<script src="{{assetURL "logs.js"}}"></script>
<script src="{{assetURL "site.js"}}"></script>
<script src="{{assetURL "reports.js"}}"></script>`)},
		"assets/scripts/site.js": &fstest.MapFile{Data: []byte(`import * as labels from "../../scripts/label.js";
console.log(labels.onReady ?? labels.label);
import("./lazy.js").then(m => console.log(m.label));`)},
		"assets/scripts/lazy.js": &fstest.MapFile{Data: []byte(`export const label = "lazy label";`)},
		"reports/entry.js":       &fstest.MapFile{Data: []byte(`console.log(this, "reports ready");`)},
		"scripts/label.js":       &fstest.MapFile{Data: []byte(`export const label = "embedded label";`)},
		"page.tmpl":              &fstest.MapFile{},
		"scripts/logs.tmpl":      &fstest.MapFile{Data: []byte(`{{include "scripts/setup.js"}}{{include "scripts/init.js"}}`)},
		"scripts/setup.js":       &fstest.MapFile{Data: []byte("const label = '{{ready}}';\n")},
		"scripts/init.js":        &fstest.MapFile{Data: []byte("console.log(label);\n")},
		"styles/logs.tmpl":       &fstest.MapFile{Data: []byte(`{{include "styles/base.css"}}{{include "styles/theme.css"}}`)},
		"styles/base.css":        &fstest.MapFile{Data: []byte("p { color: red; }\n")},
		"styles/theme.css":       &fstest.MapFile{Data: []byte("p { color: blue; }\n")},
	}
}
