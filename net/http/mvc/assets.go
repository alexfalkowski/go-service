package mvc

import (
	"fmt"
	"html/template"
	"path"

	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc/internal/assets"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc/internal/static"
	"github.com/alexfalkowski/go-service/v3/net/url"
	"github.com/alexfalkowski/go-service/v3/strings"
)

// Asset describes one static asset. Set exactly one of File, Manifest, or EntryPoint.
type Asset struct {
	// Name is the relative URL path below the asset prefix and the key used by assetURL and inlineCSS.
	// Its extension determines the response content type. Use trusted sources for .css assets
	// because inlineCSS inserts their contents directly into a style element.
	Name string

	// File is the application filesystem path of an asset served as-is.
	File string

	// Manifest is the application filesystem path of a text/template manifest.
	// Its include function inserts a file's raw contents using a filesystem-relative path.
	Manifest string

	// EntryPoint is the application filesystem path of a JavaScript module.
	// MVC bundles it and its explicit relative imports into one strict-mode browser script at startup.
	// Computed module paths, import attributes, and import.meta cause NewAssets to return an error.
	// The conventional main entry point is assets/scripts/site.js.
	EntryPoint string
}

// NewAssets loads the declared assets from fsys and fingerprints their final bytes with SHA-256.
// Provide the result through [ServerParams.Assets] to mount the routes at startup.
// Asset routes follow the transport's configured authentication and access policy by default.
// Pass [StaticOption] values to configure authentication and caching for all routes in the declaration.
// Prefix is a clean absolute URL path such as /assets. Prefix and asset names use literal URL paths
// that require no escaping. The constructor returns an error on duplicate names, invalid paths,
// unreadable sources, or errors assembling manifests or bundling JavaScript.
func NewAssets(fsys io.FS, prefix string, declarations []Asset, opts ...StaticOption) (*Assets, error) {
	if !strings.HasPrefix(prefix, "/") || path.Clean(prefix) != prefix || !isLiteralAssetPath(prefix) {
		return nil, fmt.Errorf("mvc: invalid asset prefix %q", prefix)
	}

	set := &Assets{
		files:   make(map[string]assets.Asset, len(declarations)),
		css:     make(map[string]template.CSS),
		options: options(opts...),
	}
	for _, asset := range declarations {
		if asset.Name == "." || !io.ValidPath(asset.Name) || !isLiteralAssetPath(asset.Name) {
			return nil, fmt.Errorf("mvc: invalid asset name %q", asset.Name)
		}
		if _, exists := set.files[asset.Name]; exists {
			return nil, fmt.Errorf("mvc: duplicate asset %q", asset.Name)
		}

		route := path.Join(prefix, asset.Name)
		prepared, err := assets.Load(fsys, route, asset.File, asset.Manifest, asset.EntryPoint)
		if err != nil {
			return nil, fmt.Errorf("mvc: load asset %q: %w", asset.Name, err)
		}

		set.add(asset, prepared)
	}

	return set, nil
}

// Assets holds the static asset bodies, versioned URLs, and route options prepared at startup.
// Its contents are immutable and may be shared across servers and requests.
type Assets struct {
	files   map[string]assets.Asset
	css     map[string]template.CSS
	options *staticOptions
}

func (a *Assets) add(asset Asset, prepared assets.Asset) {
	a.files[asset.Name] = prepared
	if !strings.IsEmpty(asset.EntryPoint) || strings.ToLower(path.Ext(asset.Name)) != ".css" {
		return
	}

	// A literal end tag can close the style element even inside a CSS string or comment.
	css := bytes.String(prepared.Content)
	if strings.Contains(strings.ToLower(css), "</style") {
		return
	}
	a.css[asset.Name] = template.CSS(css) //nolint:gosec // Only trusted CSS from application declarations reaches this conversion.
}

func (a *Assets) assetURL(name string) (string, error) {
	asset, ok := a.files[name]
	if !ok {
		return "", fmt.Errorf("mvc: unknown asset %q", name)
	}
	return asset.URL, nil
}

func (a *Assets) inlineCSS(name string) (template.CSS, error) {
	if css, ok := a.css[name]; ok {
		return css, nil
	}
	if _, ok := a.files[name]; !ok {
		return "", fmt.Errorf("mvc: unknown asset %q", name)
	}
	return "", fmt.Errorf("mvc: asset %q cannot be inlined as CSS", name)
}

func (s *Server) registerAssets(assets *Assets) {
	for _, asset := range assets.files {
		handler := func(res http.ResponseWriter, req *http.Request) {
			query, err := url.ParseQuery(req.URL.RawQuery)
			versions, hasVersion := query["v"]
			matchesFingerprint := len(versions) == 1 && versions[0] == asset.Fingerprint
			invalidVersion := hasVersion && !matchesFingerprint

			if err != nil || invalidVersion {
				res.Header().Set("Cache-Control", "no-store")
				res.WriteHeader(http.StatusNotFound)
				return
			}

			static.Write(res, asset.Route, bytes.NewReader(asset.Content), int64(len(asset.Content)), assets.options.cacheControl)
		}

		s.registerStatic(asset.Route, handler, assets.options)
	}
}

func isLiteralAssetPath(name string) bool {
	return (&url.URL{Path: name}).EscapedPath() == name
}
