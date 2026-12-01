package cloudflared

import (
	"bytes"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/WhitenWhiten/topophany/internal/adapters/promtext"
)

// MetricsBudget is the most a /metrics body may be. The live capture was
// 16 KiB; 1 MiB leaves room for the exporter's unrelated Go and process
// families without letting a foreign listener fill memory.
const MetricsBudget = promtext.Budget

// Bounds for one exposition line. A line over these is skipped whole, so a
// single hostile sample cannot allocate without limit.
const (
	maxMetricIntegerDigits = 18
	maxConnectorVersion    = 24
)

// A version is a bounded token: the observed connector version 2026.10.0 is
// nine characters, and a bound that could not hold it would hide the very
// value the fact exists to report. Prerelease suffixes stay inside 24.
var versionToken = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z._+-]{0,23}$`)

// allowedFamilies are the only metric families this adapter reads. Every
// other line, including the exporter's Go and process families and
// cloudflared_tunnel_response_by_code, is skipped once its name is read.
var allowedFamilies = map[string]bool{
	"cloudflared_tunnel_server_locations": true,
	"cloudflared_tunnel_ha_connections":   true,
	"cloudflared_tunnel_total_requests":   true,
	"cloudflared_tunnel_request_errors":   true,
	"cloudflared_tunnel_active_streams":   true,
	"cloudflared_tunnel_timer_retries":    true,
	"build_info":                          true,
}

// Metrics is what the allowlisted families reported. A nil count means the
// family was absent, which is not the same as a reported zero. TimerRetries
// is parsed because the allowlist names it, but no observation fact carries
// it: the eight-fact budget is spent on the eight facts this adapter documents.
// ServerLocations is the capped list the connection_colos fact prints; the
// colo policy compares allLocations, every distinct colo the report named.
type Metrics struct {
	ServerLocations  []string // lowercase colos, sorted, at most eight
	HAConnections    *int64
	TotalRequests    *int64
	RequestErrors    *int64
	ActiveStreams    *int64
	TimerRetries     *int64
	ConnectorVersion string
	allLocations     []string // every distinct lowercase colo, sorted
	parsed           bool
}

// Parsed reports whether at least one allowlisted sample carried a readable
// integer. A listener that answers 200 with no known family is not readable
// telemetry, and the adapter treats it as a monitor error.
func (m Metrics) Parsed() bool { return m.parsed }

// Count returns a count as a decimal fact and whether it was reported.
func (m Metrics) Count(p *int64) (string, bool) {
	if p == nil {
		return "", false
	}
	return strconv.FormatInt(*p, 10), true
}

// ParseMetrics reads the allowlisted families from a Prometheus text
// exposition. It never returns line text: labels are used by name, and every
// other sample is skipped. Malformed lines and malformed values are skipped,
// not errors, because the body is only 1 MiB and a monitor error is the
// adapter's decision at the read boundary.
func ParseMetrics(body []byte) Metrics {
	var m Metrics
	if len(body) > MetricsBudget {
		return m
	}
	colos := map[string]bool{}
	for sample := range promtext.Samples(body, func(name string) bool { return allowedFamilies[name] }) {
		name, labels, raw := sample.Name, sample.Labels, sample.Value
		value, ok := metricInteger(raw)
		if !ok {
			continue
		}
		m.parsed = true
		switch name {
		case "cloudflared_tunnel_server_locations":
			if value != 1 {
				continue
			}
			// The label is documented lowercase, while Cloudflare writes
			// colos uppercase elsewhere; normalize the report to the
			// documented lowercase fact shape either way.
			colo := strings.ToLower(labels["edge_location"])
			if coloToken.MatchString(colo) {
				colos[colo] = true
			}
		case "build_info":
			if version := labels["version"]; versionToken.MatchString(version) {
				m.ConnectorVersion = version
			}
		case "cloudflared_tunnel_ha_connections":
			m.HAConnections = count(value)
		case "cloudflared_tunnel_total_requests":
			m.TotalRequests = count(value)
		case "cloudflared_tunnel_request_errors":
			m.RequestErrors = count(value)
		case "cloudflared_tunnel_active_streams":
			m.ActiveStreams = count(value)
		case "cloudflared_tunnel_timer_retries":
			m.TimerRetries = count(value)
		}
	}
	if len(colos) > 0 {
		m.allLocations = make([]string, 0, len(colos))
		for colo := range colos {
			m.allLocations = append(m.allLocations, colo)
		}
		sort.Strings(m.allLocations)
		// The fact keeps the first eight; the full slice expression stops an
		// append to it from overwriting the colos the policy still compares.
		keep := min(len(m.allLocations), MaxColos)
		m.ServerLocations = m.allLocations[:keep:keep]
	}
	return m
}

// metricInteger accepts a non-negative integer within the eighteen-digit
// bound. Prometheus exporters switch a large counter to exponent form
// (`1e+06`), so an exponent whose value is integral is read too; a fractional
// value, a signed mantissa, NaN, Inf or an overflowing value is not, which
// keeps every fact a bounded decimal.
func metricInteger(b []byte) (int64, bool) {
	if len(b) == 0 || len(b) > 32 {
		return 0, false
	}
	e := bytes.IndexAny(b, "eE")
	if e < 0 && bytes.IndexByte(b, '.') < 0 {
		return plainInteger(b)
	}
	mantissa, power := b, 0
	if e >= 0 {
		if bytes.IndexAny(b[e+1:], "eE") >= 0 {
			return 0, false
		}
		var exponent []byte
		mantissa, exponent = b[:e], b[e+1:]
		sign := 1
		if len(exponent) > 0 && (exponent[0] == '+' || exponent[0] == '-') {
			if exponent[0] == '-' {
				sign = -1
			}
			exponent = exponent[1:]
		}
		// A larger exponent can only overflow or be fractional; bounding
		// its digits bounds the work.
		if len(exponent) == 0 || len(exponent) > 3 {
			return 0, false
		}
		for _, c := range exponent {
			if c < '0' || c > '9' {
				return 0, false
			}
			power = power*10 + int(c-'0')
		}
		power *= sign
	}
	dot := bytes.IndexByte(mantissa, '.')
	digits, fraction := mantissa, 0
	if dot >= 0 {
		if dot == 0 || dot == len(mantissa)-1 || bytes.IndexByte(mantissa[dot+1:], '.') >= 0 {
			return 0, false
		}
		fraction = len(mantissa) - dot - 1
		digits = make([]byte, 0, len(mantissa)-1)
		digits = append(append(digits, mantissa[:dot]...), mantissa[dot+1:]...)
	}
	if len(digits) == 0 {
		return 0, false
	}
	for _, c := range digits {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	scale := power - fraction
	if scale < 0 {
		need := -scale
		if need > len(digits) {
			return 0, false
		}
		for _, c := range digits[len(digits)-need:] {
			if c != '0' {
				return 0, false
			}
		}
		digits, scale = digits[:len(digits)-need], 0
	}
	start := 0
	for start < len(digits) && digits[start] == '0' {
		start++
	}
	digits = digits[start:]
	if len(digits) == 0 {
		return 0, true
	}
	if len(digits)+scale > maxMetricIntegerDigits {
		return 0, false
	}
	var n int64
	for _, c := range digits {
		n = n*10 + int64(c-'0')
	}
	for i := 0; i < scale; i++ {
		n *= 10
	}
	return n, true
}

func plainInteger(b []byte) (int64, bool) {
	if len(b) == 0 || len(b) > maxMetricIntegerDigits {
		return 0, false
	}
	var n int64
	for _, c := range b {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int64(c-'0')
	}
	return n, true
}

func count(value int64) *int64 { return &value }
