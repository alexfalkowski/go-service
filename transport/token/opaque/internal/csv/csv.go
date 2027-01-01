package csv

import (
	"encoding/csv"
	"fmt"

	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/alexfalkowski/go-service/v4/slices"
	"github.com/alexfalkowski/go-service/v4/transport/token/errors"
)

func readRegistry(fs *os.FS, source string) ([][]string, error) {
	data, err := fs.ReadSource(source)
	if err != nil {
		return nil, fmt.Errorf("%w: opaque.registry: cannot read source", errors.ErrInvalidConfig)
	}

	rows, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("%w: opaque.registry: malformed CSV", errors.ErrInvalidConfig)
	}

	if len(rows) == 0 {
		return nil, nil
	}

	// The CSV reader requires every row to have the same field count as the header.
	if !slices.Equal(rows[0], []string{"id", "subject", "hash", "expires_at"}) {
		return nil, fmt.Errorf("%w: opaque.registry: invalid CSV header", errors.ErrInvalidConfig)
	}
	return rows[1:], nil
}
