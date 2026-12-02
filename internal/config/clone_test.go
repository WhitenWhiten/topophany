package config_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

func TestConfigCloneDetachesEveryMutableField(t *testing.T) {
	c := testkit.Config()
	c.Nodes[0].Location = &model.Location{Lat: 1, Lon: 2}
	c.Endpoints[0].Via = []string{"external"}
	c.Services[0].DependsOn = []string{"notes"}
	c.Paths[0].DependsOn = []string{"backup"}
	c.Paths[0].Proxies = []model.Proxy{{Address: "127.0.0.1:8080"}}
	x := &c.Checks[0]
	x.External = &model.ExternalBinding{Assertions: &model.ResourceAssertions{
		CPUPercentMax: new(85.0), MemoryPercentMax: new(90.0), DiskPercentMax: new(95.0),
	}}
	x.HTTP.Status = []int{200}
	x.HTTP.Headers = map[string]string{"Response": "yes"}
	x.HTTP.RequestHeaders = map[string]string{"X-Key": "private"}
	x.HTTP.RequestHeaderEnvs = map[string]string{"CF-Access-Client-Id": "TOPH_ACCESS_ID", "CF-Access-Client-Secret": "TOPH_ACCESS_SECRET"}
	x.HTTP.ExpectedExit = []string{"192.0.2.1"}
	x.HTTP.ExpectedPops = []string{"HKG", "NRT"}
	x.HTTP.ExitFormat = "trace"
	x.HTTP.ExpectedTrace = &model.TraceExpectations{Warp: "on", Gateway: "off", Colos: []string{"HKG", "NRT"}}
	x.DNS.ExpectedIPs = []string{"192.0.2.2"}
	settle := 120
	x.Adapter.ProviderReference = &model.MihomoProviderReference{URL: "https://publisher.invalid/members.json", Providers: []string{"dynamic"}, MaxAgeSeconds: 3600, SettleSeconds: &settle}
	tun := true
	x.Adapter.ExpectedTUN = &tun
	x.Adapter.ProviderMatchModes = map[string]string{"provider": "ordered"}
	x.Adapter.ExpectedAllowedIPs = []string{"10.0.0.0/24"}
	keepalive := 25
	x.Adapter.ExpectedKeepaliveSeconds = &keepalive
	x.Adapter.ExpectedProviders = map[string][]string{"provider": {"one", "two"}}
	connections, readyConnections := 4, 2
	x.Adapter.Cloudflared = &model.CloudflaredOptions{ExpectedConnections: &readyConnections, ExpectedColos: []string{"hkg", "sin"}}
	proxied := true
	x.Adapter.Cloudflare = &model.CloudflareOptions{
		Read: "tunnel", AccountID: "11111111111111111111111111111111", ZoneID: "33333333333333333333333333333333",
		TunnelID: "22222222222222222222222222222222", RecordName: "www.example.com", RecordType: "A",
		ExpectedProxied: &proxied, ExpectedContent: "198.51.100.7", PoolID: "44444444444444444444444444444444",
		ExpectedOrigins: []string{"192.0.2.10", "192.0.2.11"}, ExpectedConnections: &connections, ExpectedColos: []string{"HKG", "LAX"},
	}
	before, _ := json.Marshal(c)
	copy := config.Clone(c)
	if !reflect.DeepEqual(c, copy) {
		t.Fatal("clone changed values")
	}
	// Mutate all reachable fields, including slices inside map values.
	var mutate func(reflect.Value)
	mutate = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Pointer:
			if !v.IsNil() {
				mutate(v.Elem())
			}
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				mutate(v.Field(i))
			}
		case reflect.Slice:
			for i := 0; i < v.Len(); i++ {
				mutate(v.Index(i))
			}
		case reflect.Map:
			for _, k := range v.MapKeys() {
				value := reflect.New(v.Type().Elem()).Elem()
				value.Set(v.MapIndex(k))
				mutate(value)
				v.SetMapIndex(k, value)
			}
		case reflect.Bool:
			if v.CanSet() {
				v.SetBool(!v.Bool())
			}
		case reflect.String:
			if v.CanSet() {
				v.SetString("changed")
			}
		case reflect.Int:
			if v.CanSet() {
				v.SetInt(7)
			}
		case reflect.Float64:
			if v.CanSet() {
				v.SetFloat(8)
			}
		}
	}
	mutate(reflect.ValueOf(&copy).Elem())
	after, _ := json.Marshal(c)
	if string(before) != string(after) {
		t.Fatal("clone shares mutable storage")
	}
}
