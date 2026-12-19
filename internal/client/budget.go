package client

import (
	"context"
	"net/http"
	"time"
)

// A response that exceeds its budget is a protocol rejection. Only transport
// failures return a miss eligible for replica failover.
type viewerResponse struct {
	status    int
	body      []byte
	overLimit bool
}

// Keep the endpoint's share of the caller deadline across both headers and
// body. A read bound to a snapshot has only one eligible endpoint.
func (c *Client) readEndpoint(req *http.Request, i int, pinned bool, limit int64) (viewerResponse, string) {
	remaining := len(c.profile.Servers) - i
	if pinned {
		remaining = 1
	}
	ctx, cancel := endpointContext(req.Context(), remaining)
	defer cancel()
	resp, err := c.transports[i].Do(req.WithContext(ctx))
	if err != nil {
		return viewerResponse{}, unreachable(err)
	}
	result := viewerResponse{status: resp.StatusCode}
	result.body, err = readViewerBody(resp, limit)
	if err == errViewerBodyLimit {
		c.recordProtocol("response_format_invalid")
		result.overLimit = true
	} else if err != nil {
		return viewerResponse{}, "answer cut off"
	}
	return result, ""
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
