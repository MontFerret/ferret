package providers

import (
	"io"
	"net/http"
	"sync/atomic"
)

type (
	countTransport struct {
		transport http.RoundTripper
		closes    atomic.Int64
	}
	countBody struct {
		io.ReadCloser
		closes *atomic.Int64
	}
)

func (c *countTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	response, err := c.transport.RoundTrip(r)
	if err == nil {
		response.Body = &countBody{response.Body, &c.closes}
	}
	return response, err
}

func (c *countBody) Close() error {
	c.closes.Add(1)
	return c.ReadCloser.Close()
}
