package telemetry

import (
	"database/sql/driver"

	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/io"
)

type otelDriver struct {
	driver.Driver
}

type otelDriverContext struct {
	driver.Driver
	dc driver.DriverContext
}

// OpenConnector retains the registered driver on the instrumented connector.
func (d otelDriverContext) OpenConnector(dsn string) (driver.Connector, error) {
	c, err := d.dc.OpenConnector(dsn)
	if err != nil {
		return nil, err
	}
	return otelConnector{Connector: c, driver: d}, nil
}

type otelConnector struct {
	driver.Connector
	driver otelDriverContext
}

// Driver lets sql.DB.Driver identify the instrumented driver.
func (c otelConnector) Driver() driver.Driver { return c.driver }

// Close releases the underlying connector when the pool closes.
func (c otelConnector) Close() error {
	if closer, ok := c.Connector.(io.Closer); ok {
		return closer.Close()
	}
	return nil
}

type dsnConnector struct {
	driver driver.Driver
	dsn    string
}

// Driver returns the instrumented driver for this DSN.
func (c dsnConnector) Driver() driver.Driver {
	return c.driver
}

// Connect opens a connection for a driver that only implements driver.Open.
func (c dsnConnector) Connect(context.Context) (driver.Conn, error) {
	return c.driver.Open(c.dsn)
}
