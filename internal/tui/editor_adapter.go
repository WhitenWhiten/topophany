package tui

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

func editorJSON(value any) string {
	raw, err := json.Marshal(value)
	if err != nil || string(raw) == "null" {
		return ""
	}
	return string(raw)
}

func parseEditorJSON[T any](value string, dst *T) error {
	var decoded T
	if value != "" {
		if err := secure.Decode(strings.NewReader(value), &decoded, 16384); err != nil {
			return err
		}
	}
	*dst = decoded
	return nil
}

func editorAdapterFields(f *Form, a model.AdapterOptions, kindIs func(string) func(*Form) bool) {
	f.add("Peer", a.Peer, fText, "Tailscale peer or WireGuard public key").when = func(f *Form) bool {
		return kindIs("tailscale")(f) || kindIs("wireguard")(f)
	}
	f.add("Tailscale diagnostic", a.TailscaleDiagnostic, fChoice, "Optional peer diagnostic", "", "disco", "tsmp").when = kindIs("tailscale")
	f.add("WireGuard interface", a.Interface, fText, "Local WireGuard interface name").when = kindIs("wireguard")
	f.add("WireGuard allowed IPs", strings.Join(a.ExpectedAllowedIPs, ", "), fList, "Expected CIDRs").when = kindIs("wireguard")
	keepalive := ""
	if a.ExpectedKeepaliveSeconds != nil {
		keepalive = strconv.Itoa(*a.ExpectedKeepaliveSeconds)
	}
	f.add("WireGuard keepalive", keepalive, fInt, "Expected keepalive seconds. Blank collects only.").when = kindIs("wireguard")
	f.add("Mihomo token env", a.TokenEnv, fText, "Environment variable holding the controller token").when = kindIs("mihomo")
	f.add("Mihomo root proxy", a.RootProxy, fText, "Name of the proxy or group to inspect").when = kindIs("mihomo")
	f.add("Mihomo expected mode", a.ExpectedMode, fText, "Expected controller mode").when = kindIs("mihomo")
	tun := ""
	if a.ExpectedTUN != nil {
		tun = strconv.FormatBool(*a.ExpectedTUN)
	}
	f.add("Mihomo expected TUN", tun, fChoice, "Expected TUN enabled state", "", "true", "false").when = kindIs("mihomo")
	f.add("Mihomo expected providers", editorJSON(a.ExpectedProviders), fText, "JSON object mapping providers to member names").when = kindIs("mihomo")
	f.add("Mihomo provider modes", editorJSON(a.ProviderMatchModes), fText, "JSON object mapping providers to matching modes").when = kindIs("mihomo")
	f.add("Mihomo provider reference", editorJSON(a.ProviderReference), fText, "JSON specification for the independent provider list").when = kindIs("mihomo")
	f.add("Sing-box mode", a.ExpectedMode, fText, "Expected Clash API mode").when = kindIs("sing-box")
	f.add("Sing-box group", a.RootProxy, fText, "Optional group whose selection is reported").when = kindIs("sing-box")
	f.add("Sing-box token env", a.TokenEnv, fText, "Environment variable holding the Clash API token").when = kindIs("sing-box")
	f.add("Proxy traffic counter", editorJSON(a.ProxyStats), fText, "JSON with counter and optional min and max").when = func(f *Form) bool {
		return kindIs("xray")(f) || kindIs("v2ray")(f)
	}
}

func commitEditorAdapter(f *Form, x *model.Check) error {
	a := &x.Adapter
	switch x.Kind {
	case "xray", "v2ray":
		if err := parseEditorJSON(f.val("Proxy traffic counter"), &a.ProxyStats); err != nil {
			return errors.New("invalid proxy traffic counter JSON")
		}
	case "sing-box":
		a.TokenEnv, a.RootProxy, a.ExpectedMode = f.val("Sing-box token env"), f.val("Sing-box group"), f.val("Sing-box mode")
	case "tailscale":
		a.Peer, a.TailscaleDiagnostic = f.val("Peer"), f.val("Tailscale diagnostic")
	case "wireguard":
		a.Peer, a.Interface = f.val("Peer"), f.val("WireGuard interface")
		a.ExpectedAllowedIPs = nil
		if ips := f.list("WireGuard allowed IPs"); len(ips) > 0 {
			a.ExpectedAllowedIPs = ips
		}
		a.ExpectedKeepaliveSeconds = nil
		if f.val("WireGuard keepalive") != "" {
			seconds, err := f.num("WireGuard keepalive")
			if err != nil {
				return err
			}
			a.ExpectedKeepaliveSeconds = &seconds
		}
	case "mihomo":
		a.TokenEnv, a.RootProxy, a.ExpectedMode = f.val("Mihomo token env"), f.val("Mihomo root proxy"), f.val("Mihomo expected mode")
		a.ExpectedTUN = nil
		if value := f.val("Mihomo expected TUN"); value != "" {
			enabled := value == "true"
			a.ExpectedTUN = &enabled
		}
		if err := parseEditorJSON(f.val("Mihomo expected providers"), &a.ExpectedProviders); err != nil {
			return fmt.Errorf("Mihomo expected providers: %w", err)
		}
		if err := parseEditorJSON(f.val("Mihomo provider modes"), &a.ProviderMatchModes); err != nil {
			return fmt.Errorf("Mihomo provider modes: %w", err)
		}
		if err := parseEditorJSON(f.val("Mihomo provider reference"), &a.ProviderReference); err != nil {
			return fmt.Errorf("Mihomo provider reference: %w", err)
		}
	}
	return nil
}
