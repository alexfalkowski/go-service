package mvc

import (
	"fmt"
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
	// Name is the relative URL path below the asset prefix and the key used by assetURL.
	// Its extension determines the response content type.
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

	files := make(map[string]assets.Asset, len(declarations))
	for _, asset := range declarations {
		if asset.Name == "." || !io.ValidPath(asset.Name) || !isLiteralAssetPath(asset.Name) {
			return nil, fmt.Errorf("mvc: invalid asset name %q", asset.Name)
		}
		if _, exists := files[asset.Name]; exists {
			return nil, fmt.Errorf("mvc: duplicate asset %q", asset.Name)
		}

		route := path.Join(prefix, asset.Name)
		prepared, err := assets.Load(fsys, route, asset.File, asset.Manifest, asset.EntryPoint)
		if err != nil {
			return nil, fmt.Errorf("mvc: load asset %q: %w", asset.Name, err)
		}

		files[asset.Name] = prepared
	}

	return &Assets{files: files, options: options(opts...)}, nil
}

// Assets holds the static asset bodies, versioned URLs, and route options prepared at startup.
// Its contents are immutable and may be shared across servers and requests.
type Assets struct {
	files   map[string]assets.Asset
	options *staticOptions
}

func (a *Assets) assetURL(name string) (string, error) {
	asset, ok := a.files[name]
	if !ok {
		return "", fmt.Errorf("mvc: unknown asset %q", name)
	}
	return asset.URL, nil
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
