package outbox

import (
	"context"
	"errors"
	"github.com/WhitenWhiten/topophany/internal/client"
	"github.com/WhitenWhiten/topophany/internal/model"
	"time"
)

// One destination owns the receipt stream for all of its addresses. Only
// authenticated matching identities earn a POST; DNS/IP never merge targets.
func (d *Delivery) post(ctx context.Context, dest *destination, b model.Batch) error {
	dest.attemptID++
	ep := dest.endpoint
	d.mu.Lock()
	ep.CollectorID = dest.collectorID
	credentials := dest.credentials
	d.mu.Unlock()
	ep.CAFile, ep.Token, ep.TokenEnv, ep.AllowInsecure = credentials.ca, credentials.token, credentials.tokenEnv, credentials.insecure
	addresses := append([]string{ep.URL}, ep.AlternateURLs...)
	var attempt model.TransportEvent
	var last error
	for offset := range addresses {
		at := (dest.address + offset) % len(addresses)
		candidate := ep
		candidate.URL = addresses[at]
		start, stamp := time.Now(), d.Now().UTC()
		allowGzip := false
		if ep.CollectorID != "" || d.VerifyObserver != "" {
			info, err := client.IdentifyWorker(ctx, credentials.http, candidate, d.Project)
			if err == nil && d.VerifyObserver != "" && info.Observer != d.VerifyObserver {
				err = &client.Failure{Stage: "identity", Code: "collector_identity_mismatch"}
			}
			if err != nil {
				stage, server, status, retry := client.FailureDetail(err)
				event := model.TransportEvent{At: stamp, Stage: stage, Code: client.FailureCode(err), ServerCode: server, HTTPStatus: status, RetryAfterSeconds: int(retry / time.Second), DurationMS: time.Since(start).Milliseconds(), Attempts: 1, AddressAttempts: 1}
				dest.retainFailure(event)
				attempt = combineAttempts(attempt, event)
				dest.attempt = attempt
				last = err
				if !retryAddress(err) || ctx.Err() != nil {
					return err
				}
				continue
			}
			allowGzip = info.AcceptsGzip && !dest.plainUploads
			if ep.CollectorID == "" {
				d.mu.Lock()
				dest.collectorID = info.CollectorID
				d.mu.Unlock()
				ep.CollectorID = info.CollectorID
			}
		}
		event, err := client.PostBatchWithEncoding(ctx, credentials.http, candidate, b, allowGzip)
		event.At, event.DurationMS, event.AddressAttempts = stamp, time.Since(start).Milliseconds(), 1
		dest.retainFailure(event)
		attempt = combineAttempts(attempt, event)
		dest.attempt = attempt
		if err == nil {
			dest.address = at
			return nil
		}
		last = err
		var rejected *client.HTTPError
		if errors.As(err, &rejected) && rejected.EncodingRejected {
			dest.plainUploads = true
		}
		if !retryAddress(err) {
			return err
		}
		if ctx.Err() != nil {
			return err
		}
	}
	return last
}

// Aggregate one bounded event for the round; retainFailure keeps the actual
// most recent failed request separately, before a successful alias replaces it.
func combineAttempts(previous, current model.TransportEvent) model.TransportEvent {
	if previous.Attempts == 0 {
		return current
	}
	current.At = previous.At
	current.Attempts += previous.Attempts
	current.AddressAttempts += previous.AddressAttempts
	// The wire contract bounds elapsed telemetry to two minutes.
	current.DurationMS = min(120000, current.DurationMS+previous.DurationMS)
	if current.PreviousCode == "" {
		current.PreviousCode, current.PreviousStage, current.PreviousHTTPStatus = previous.Code, previous.Stage, previous.HTTPStatus
	}
	current.RetryOutcome = "recovered"
	if current.Code != "" {
		current.RetryOutcome = "failed"
	}
	return current
}

func retryAddress(err error) bool {
	switch client.FailureCode(err) {
	case "dns_failure", "dns_timeout", "tcp_failure", "tcp_timeout", "tls_failure", "tls_timeout", "connection_closed", "response_timeout", "response_read_timeout", "transport_failure":
		return true
	case "server_error":
		var h *client.HTTPError
		return errors.As(err, &h) && h.Status >= 500 && h.Status <= 599
	}
	// Authorization, throttling, configuration and storage budgets belong to
	// the recipient, so another address must not bypass their rejection.
	return false
}

// ConsolidateAliases migrates an older URL-addressed outbox before scheduling.
// Samples keep their original IDs; a crash can only replay a deduplicated sample.
func (d *Delivery) ConsolidateAliases(q *Queue) error {
	for i := range d.destinations {
		ep := d.destinations[i].endpoint
		if len(ep.AlternateURLs) == 0 {
			continue
		}
		ids := []string{}
		for _, address := range ep.AlternateURLs {
			ids = append(ids, Recipient(address))
		}
		if err := q.consolidateRecipients(Recipient(ep.URL), ids); err != nil {
			return err
		}
	}
	return nil
}
