package singbox

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/WhitenWhiten/topophany/internal/adapters"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

const PathEvidence = "sing_box_runtime_reported"

func Validate(x model.Check, target string) error {
	u, err := url.Parse(target)
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || len(target) > 2048 || secure.Text(target) != target {
		return errors.New("sing-box requires an HTTP(S) Clash API base URL")
	}
	a := x.Adapter
	if a.ExpectedTUN != nil || a.ProviderReference != nil || len(a.ExpectedProviders) > 0 || len(a.ProviderMatchModes) > 0 {
		return errors.New("sing-box Clash API does not expose these Mihomo-specific assertions")
	}
	if len(a.ExpectedMode) > 64 || secure.Text(a.ExpectedMode) != a.ExpectedMode || strings.TrimSpace(a.ExpectedMode) != a.ExpectedMode ||
		len(a.RootProxy) > 128 || secure.Text(a.RootProxy) != a.RootProxy || strings.TrimSpace(a.RootProxy) != a.RootProxy {
		return errors.New("invalid sing-box mode or group selector")
	}
	return nil
}

func Collect(ctx context.Context, client *http.Client, resolve func(string) (string, error), x model.Check, target string, o *model.Observation) error {
	if err := Validate(x, target); err != nil {
		return adapters.Local("setup", "invalid_sing_box_options")
	}
	if resolve == nil {
		resolve = secure.SecretEnv
	}
	token := ""
	if x.Adapter.TokenEnv != "" {
		value, err := resolve(x.Adapter.TokenEnv)
		if err != nil || value == "" || len(value) > 4096 || strings.ContainsAny(value, " \n\r\t") {
			return adapters.Local("setup", "adapter_secret_missing")
		}
		token = value
	}
	var settings struct {
		Mode string `json:"mode"`
	}
	if err := read(ctx, client, target, token, "configs", &settings); err != nil {
		return err
	}
	mode := strings.TrimSpace(settings.Mode)
	if mode == "" || len(mode) > 64 || secure.Text(mode) != mode {
		return adapters.Local("adapter_api", "sing_box_mode_unavailable")
	}
	if x.Adapter.RootProxy != "" {
		var routes struct {
			Proxies map[string]struct {
				Now string `json:"now"`
			} `json:"proxies"`
		}
		if err := read(ctx, client, target, token, "proxies", &routes); err != nil {
			return err
		}
		if entry := routes.Proxies[x.Adapter.RootProxy]; entry.Now == "" {
			return adapters.Local("adapter_api", "sing_box_group_unavailable")
		}
		o.Facts["group_selected"] = "true"
	}
	o.Outcome, o.Stage = "ok", "adapter_api"
	switch mode := strings.ToLower(mode); mode {
	case "rule", "global", "direct":
		o.Facts["sing_box_mode"] = mode
	default:
		o.Facts["sing_box_mode"] = "custom"
	}
	if x.Adapter.ExpectedMode != "" && !strings.EqualFold(x.Adapter.ExpectedMode, mode) {
		o.Outcome, o.Code, o.Detail = "policy", "sing_box_mode_mismatch", "reported sing-box mode differs from the configured mode"
	}
	return nil
}

func read(ctx context.Context, client *http.Client, base, token, part string, value any) error {
	target, err := url.JoinPath(base, part)
	if err != nil {
		return adapters.Local("setup", "invalid_adapter_url")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return adapters.Local("setup", "invalid_adapter_url")
	}
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return adapters.Local("adapter_api", "sing_box_api_unavailable")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return adapters.Local("adapter_api", "sing_box_request_refused")
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil || len(raw) > 1<<20 || secure.JSONBudget(raw) != nil || json.Unmarshal(raw, value) != nil {
		return adapters.Local("adapter_api", "sing_box_invalid_response")
	}
	return nil
}
