package client

import (
	"context"
	"net/http"
	"time"
)

// Keep the endpoint's share of the caller deadline across both headers and
// body. A read bound to a snapshot has only one eligible endpoint.
func (c *Client) readEndpoint(req *http.Request, i int, pinned bool, limit int64) (status int, data []byte, miss string) {
	remaining := len(c.profile.Servers) - i
	if pinned {
		remaining = 1
	}
	ctx, cancel := endpointContext(req.Context(), remaining)
	defer cancel()
	resp, err := c.transports[i].Do(req.WithContext(ctx))
	if err != nil {
		return 0, nil, unreachable(err)
	}
	data, err = readViewerBody(resp, limit)
	if err != nil {
		return 0, nil, "answer cut off"
	}
	return resp.StatusCode, data, ""
}

// Divide a caller's remaining read budget among the endpoints still eligible
// for failover. This also bounds response bodies, not only header arrival.
// Without a caller deadline the transport retains its normal timeout.
func endpointContext(ctx context.Context, remaining int) (context.Context, context.CancelFunc) {
	if deadline, ok := ctx.Deadline(); ok && remaining > 1 {
		return context.WithTimeout(ctx, time.Until(deadline)/time.Duration(remaining))
	}
	return context.WithCancel(ctx)
}
