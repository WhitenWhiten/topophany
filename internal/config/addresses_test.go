package config_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

func TestAddressReferencesPreserveSourceAndMeasurementIdentity(t *testing.T) {
	c := testkit.Config()
	original := config.Contracts(c)
	c.Addresses = map[string]string{"cloud": "192.0.2.10"}
	old := c.Endpoints[0].Address
	c.Endpoints[0].Address = strings.ReplaceAll(old, "192.0.2.10", "${cloud}")
	if e := config.Validate(c); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(config.Contracts(c), original) {
		t.Fatal("equivalent address reference reset history")
	}
	raw, _ := json.Marshal(c)
	got, e := config.Decode(strings.NewReader(string(raw)))
	if e != nil {
		t.Fatal(e)
	}
	if got.Endpoints[0].Address != c.Endpoints[0].Address {
		t.Fatal("decoder flattened references")
	}
	public := config.Public(c)
	if public.Endpoints[0].Address != old || public.Addresses != nil {
		t.Fatal("public topology contains unresolved references", public.Endpoints[0])
	}
	copy := config.Clone(c)
	copy.Addresses["cloud"] = "192.0.2.9"
	if c.Addresses["cloud"] != "192.0.2.10" {
		t.Fatal("shared address map")
	}
	after := config.Contracts(copy)
	var changed int
	for id, contract := range original {
		if after[id] != contract {
			changed++
		}
	}
	expected := 0
	for _, check := range c.Checks {
		if check.Endpoint == c.Endpoints[0].ID {
			expected++
		}
	}
	if changed != expected {
		t.Fatal("unrelated measurement changed", changed)
	}
}
func TestAddressReferencesFailClosed(t *testing.T) {
	for _, value := range []string{"https://example.com/?token=secret", "https://example.com:/", "https://example.com/#fragment", "https://example.com:65536/", "https://user:password@example.com/", "user:password@example.com", "${recursive}", "a\nexample.com", ""} {
		c := testkit.Config()
		c.Addresses = map[string]string{"target": value}
		if e := config.Validate(c); e == nil {
			t.Fatal("accepted non-address", value)
		}
	}
	c := testkit.Config()
	c.Endpoints[0].Address = "http://${missing}:8080/"
	if e := config.Validate(c); e == nil {
		t.Fatal("missing reference accepted")
	}
	c.Addresses = map[string]string{"missing": "127.0.0.1"}
	if e := config.Validate(c); e != nil {
		t.Fatal(e)
	}
	delete(c.Addresses, "missing")
	if e := config.Validate(c); e == nil {
		t.Fatal("deleted referenced address accepted")
	}
}

func TestAddressReferencesExpandSourceAndAdapterFields(t *testing.T) {
	c := externalConfig(t)
	c.Sources[0].Target = "https://probe.invalid:9443/v1/objects"
	c.Sources[0].ServerName = "probe.invalid"
	c.Sources[0].ResolveIP = "192.0.2.10"
	c.Sources[0].BindIP = "192.0.2.11"
	literal := config.Contracts(c)
	c.Addresses = map[string]string{
		"api": c.Sources[0].Target, "host": "probe.invalid",
		"ip": "192.0.2.10", "bind": "192.0.2.11",
		"network": "2001:db8::/64", "dns": "[2001:db8::1]:53",
	}
	c.Sources[0].Target, c.Sources[0].ServerName = "${api}", "${host}"
	c.Sources[0].ResolveIP, c.Sources[0].BindIP = "${ip}", "${bind}"
	if err := config.Validate(c); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(config.Contracts(c), literal) {
		t.Fatal("equivalent source aliases changed the contracts")
	}
	if public := config.Public(c); public.Sources[0].Target != "https://probe.invalid:9443/v1/objects" || public.Sources[0].ResolveIP != "192.0.2.10" {
		t.Fatalf("source endpoints not resolved: %+v", public.Sources[0])
	}
	x := model.Check{Target: "${dns}", DNS: model.DNSOptions{Type: "CNAME", ExpectedRecords: []string{"${host}"}}}
	resolved, err := config.ResolveCheck(c, x)
	if err != nil || resolved.Target != "[2001:db8::1]:53" || resolved.DNS.ExpectedRecords[0] != "probe.invalid" {
		t.Fatalf("DNS references: %+v, %v", resolved, err)
	}
	x.DNS.Type = "TXT"
	x.Adapter.ExpectedAllowedIPs = []string{"${network}"}
	resolved, err = config.ResolveCheck(c, x)
	if err != nil || resolved.Adapter.ExpectedAllowedIPs[0] != "2001:db8::/64" || resolved.DNS.ExpectedRecords[0] != "${host}" {
		t.Fatalf("expected address and literal TXT: %+v, %v", resolved, err)
	}
	delete(c.Addresses, "ip")
	if err := config.Validate(c); err == nil {
		t.Fatal("deleting the source's referenced address succeeded")
	}
}

func TestReferencesCannotHideInsecureCredentialTransport(t *testing.T) {
	c := testkit.Config()
	c.Addresses = map[string]string{"controller": "127.0.0.1"}
	c.Checks[0].Target = "http://${controller}:9097/?token=private"
	if e := config.Validate(c); e != nil {
		t.Fatal(e)
	}
	c.Addresses["controller"] = "192.0.2.9"
	if e := config.Validate(c); e == nil {
		t.Fatal("public plaintext credential transport accepted through a reference")
	}
}
