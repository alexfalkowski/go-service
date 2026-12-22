package test

import (
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/content"
)

// HTTPClient is shared by tests without a server. Leave its settings unchanged.
var HTTPClient = &http.Client{}

// ClientContent shares the test codecs and pool across HTTP clients.
var ClientContent = content.NewContent(UnaryContent, StreamContent, Pool)
