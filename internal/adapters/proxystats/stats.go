package proxystats

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"strings"

	"github.com/WhitenWhiten/topophany/internal/adapters"
	"github.com/WhitenWhiten/topophany/internal/adapters/grpcwire"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

const PathEvidence = "proxy_counters_reported"

func Validate(x model.Check, target string) error {
	address, err := netip.ParseAddrPort(target)
	if err != nil || address.Port() == 0 || !address.Addr().Unmap().IsLoopback() || address.Addr().Zone() != "" ||
		x.Path != "" || x.BindIP != "" || x.ResolveIP != "" || x.ServerName != "" || x.CAFile != "" || x.Adapter.TokenEnv != "" {
		return errors.New("xray and v2ray stats require a direct literal loopback host:port")
	}
	opts := x.Adapter.ProxyStats
	if opts == nil {
		return errors.New("xray and v2ray require adapter.proxy_stats")
	}
	parts := strings.Split(opts.Counter, ">>>")
	if len(opts.Counter) > 256 || secure.Text(opts.Counter) != opts.Counter || len(parts) != 4 || parts[1] == "" ||
		(parts[0] != "inbound" && parts[0] != "outbound" && parts[0] != "user") || parts[2] != "traffic" ||
		(parts[3] != "uplink" && parts[3] != "downlink") {
		return errors.New("proxy_stats requires one exact traffic counter name")
	}
	if opts.Min != nil && *opts.Min > math.MaxInt64 || opts.Max != nil && *opts.Max > math.MaxInt64 ||
		opts.Min != nil && opts.Max != nil && *opts.Min > *opts.Max {
		return errors.New("invalid proxy_stats bounds")
	}
	return nil
}

func Collect(ctx context.Context, client *http.Client, x model.Check, target string, o *model.Observation) error {
	if err := Validate(x, target); err != nil {
		return adapters.Local("setup", "invalid_proxy_stats_options")
	}
	pkg := "v2ray.core.app.stats.command"
	if x.Kind == "xray" {
		pkg = "xray.app.stats.command"
	}
	p := x.Adapter.ProxyStats
	response, err := grpcwire.Unary(ctx, client, "http://"+target+"/"+pkg+".StatsService/GetStats", grpcwire.StringField(1, p.Counter))
	if err != nil {
		return adapters.Local("adapter_api", "proxy_stats_unavailable")
	}
	value, err := counterValue(response, p.Counter)
	if err != nil {
		return adapters.Local("adapter_api", "invalid_proxy_stats")
	}
	o.Outcome, o.Stage = "ok", "adapter_api"
	o.Facts["traffic_bytes"] = strconv.FormatUint(value, 10)
	if p.Min != nil && value < *p.Min || p.Max != nil && value > *p.Max {
		o.Outcome, o.Code, o.Detail = "policy", "proxy_stats_threshold", "reported traffic counter is outside the configured bounds"
	}
	return nil
}

func counterValue(raw []byte, counter string) (uint64, error) {
	var stat []byte
	if err := grpcwire.Fields(raw, func(f grpcwire.Field) error {
		if f.Number == 1 {
			if f.Wire != 2 || stat != nil {
				return grpcwire.ErrMessage
			}
			stat = f.Bytes
		}
		return nil
	}); err != nil {
		return 0, err
	}
	var name string
	var number uint64
	var hasName, hasNumber bool
	err := grpcwire.Fields(stat, func(f grpcwire.Field) error {
		switch f.Number {
		case 1:
			if hasName || f.Wire != 2 {
				return grpcwire.ErrMessage
			}
			name, hasName = string(f.Bytes), true
		case 2:
			if hasNumber || f.Wire != 0 || f.NumberValue > math.MaxInt64 {
				return grpcwire.ErrMessage
			}
			number, hasNumber = f.NumberValue, true
		}
		return nil
	})
	if err != nil || !hasName || name != counter {
		return 0, grpcwire.ErrMessage
	}
	return number, nil
}
