package config

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

func DNSRecordType(name string) uint16 {
	switch name {
	case "A":
		return 1
	case "AAAA":
		return 28
	case "CNAME":
		return 5
	case "TXT":
		return 16
	case "MX":
		return 15
	case "NS":
		return 2
	case "SRV":
		return 33
	}
	return 0
}

func dnsNameValid(name string) bool {
	if name == "" || len(name) > 253 {
		return false
	}
	for label := range strings.SplitSeq(strings.TrimSuffix(name, "."), ".") {
		if len(label) == 0 || len(label) > 63 || strings.IndexFunc(label, func(r rune) bool { return r <= 32 || r >= 127 || r == '\\' }) >= 0 {
			return false
		}
	}
	return true
}

// DNSRecordValue canonicalizes a declared record assertion. DNS labels
// compare case-insensitively. TXT uses the concatenated strings literally.
func DNSRecordValue(typ, value string) (string, error) {
	invalid := errors.New("invalid expected DNS record value")
	if len(value) > 512 || secure.Text(value) != value {
		return "", invalid
	}
	if typ == "TXT" {
		return value, nil
	}
	fields := strings.Fields(value)
	numbers := 0
	switch typ {
	case "MX":
		numbers = 1
	case "SRV":
		numbers = 3
	}
	if len(fields) != numbers+1 || fields[numbers] != "." && !dnsNameValid(fields[numbers]) {
		return "", invalid
	}
	if fields[numbers] != "." {
		fields[numbers] = strings.ToLower(strings.TrimSuffix(fields[numbers], "."))
	}
	for i := range numbers {
		n, err := strconv.ParseUint(fields[i], 10, 16)
		if err != nil {
			return "", invalid
		}
		fields[i] = strconv.FormatUint(n, 10)
	}
	return strings.Join(fields, " "), nil
}

func validateDNSCheck(c model.Config, x model.Check) error {
	t := Target(c, x)
	if (x.DNS.Transport == "" || x.DNS.Transport == "udp") && len(Path(c, x.Path).Proxies) != 0 {
		return errors.New("DNS over UDP cannot use a stream proxy path; select tcp, dot or doh")
	}
	// The transport decides the target rule: the three stream/one
	// datagram transports take a resolver host:port (Dot is usually
	// 853, but any port is the operator's), while DoH takes an https
	// URL whose path may select the endpoint. An unknown transport is
	// refused rather than silently executed as UDP.
	switch x.DNS.Transport {
	case "", "udp", "tcp", "dot":
		if e := HostPort(t); e != nil {
			return fmt.Errorf("check %s: %w", x.ID, e)
		}
	case "doh":
		u, e := url.Parse(t)
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
			return fmt.Errorf("check %s: a doh target must be an https URL with a host and optional path, without userinfo, query or fragment", x.ID)
		}
	default:
		return fmt.Errorf("check %s: dns transport must be empty, udp, tcp, dot or doh", x.ID)
	}

	if !dnsNameValid(x.DNS.Name) {
		return errors.New("invalid DNS name")
	}
	if DNSRecordType(x.DNS.Type) == 0 {
		return errors.New("DNS type must be A, AAAA, CNAME, TXT, MX, NS or SRV")
	}
	addresses := x.DNS.Type == "A" || x.DNS.Type == "AAAA"
	if !addresses && len(x.DNS.ExpectedIPs) > 0 || addresses && len(x.DNS.ExpectedRecords) > 0 || len(x.DNS.ExpectedRecords) > 32 {
		return errors.New("DNS address checks use expected_ips; other types use up to 32 expected_records")
	}
	for _, record := range x.DNS.ExpectedRecords {
		if _, err := DNSRecordValue(x.DNS.Type, record); err != nil {
			return err
		}
	}
	for _, ip := range x.DNS.ExpectedIPs {
		if _, e := netip.ParseAddr(ip); e != nil {
			return errors.New("invalid expected DNS IP")
		}
	}
	return nil
}
