package assets

import (
	"crypto/sha256"
	"fmt"
	"text/template"

	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/strings"
)

// Load prepares and fingerprints an asset from fsys for a validated route.
// Exactly one of file, manifest, and entryPoint must be a non-empty filesystem path.
func Load(fsys io.FS, route, file, manifest, entryPoint string) (Asset, error) {
	content, err := readSource(fsys, file, manifest, entryPoint)
	if err != nil {
		return Asset{}, err
	}

	fingerprint := fmt.Sprintf("%x", sha256.Sum256(content))
	return Asset{
		Route:       route,
		URL:         route + "?v=" + fingerprint,
		Fingerprint: fingerprint,
		Content:     content,
	}, nil
}

// Asset holds the immutable content and version information for one static route.
type Asset struct {
	// Route is the URL path where MVC serves the asset.
	Route string

	// URL is the route with its fingerprint in the v query parameter.
	URL string

	// Fingerprint is the hex-encoded SHA-256 digest of Content.
	Fingerprint string

	// Content is the final body served to clients. Callers must treat it as read-only.
	Content []byte
}

func readSource(fsys io.FS, file, manifest, entryPoint string) ([]byte, error) {
	var sources int
	for _, source := range [...]string{file, manifest, entryPoint} {
		if !strings.IsEmpty(source) {
			sources++
		}
	}
	if sources != 1 {
		return nil, errors.New("expected exactly one of File, Manifest, or EntryPoint")
	}
	if !strings.IsEmpty(file) {
		return io.ReadFile(fsys, file)
	}
	if !strings.IsEmpty(entryPoint) {
		return bundleJavaScript(fsys, entryPoint)
	}

	return renderManifest(fsys, manifest)
}

func renderManifest(fsys io.FS, name string) ([]byte, error) {
	manifest, err := io.ReadFile(fsys, name)
	if err != nil {
		return nil, err
	}

	include := func(name string) (string, error) {
		content, err := io.ReadFile(fsys, name)
		return bytes.String(content), err
	}
	tmpl, err := template.New(name).Funcs(template.FuncMap{"include": include}).Parse(bytes.String(manifest))
	if err != nil {
		return nil, err
	}

	var content bytes.Buffer
	if err := tmpl.Execute(&content, nil); err != nil {
		return nil, err
	}
	return content.Bytes(), nil
}
