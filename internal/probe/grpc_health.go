package probe

import (
	"context"
	"net/http"
	"strings"

	"github.com/WhitenWhiten/topophany/internal/adapters/grpcwire"
	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
)

func grpcHealth(ctx context.Context, c model.Config, d Dialer, x model.Check, target string, o *model.Observation) error {
	if err := config.ValidateGRPCHealth(c, x); err != nil {
		return local("setup", "invalid_grpc_health_options")
	}
	client, closeClient, err := adapterHTTP(d, x, target)
	if err != nil {
		return err
	}
	defer closeClient()
	tr := client.Transport.(*http.Transport)
	tr.Protocols = &http.Protocols{}
	if strings.HasPrefix(target, "http://") {
		tr.Protocols.SetUnencryptedHTTP2(true)
	} else {
		tr.Protocols.SetHTTP2(true)
	}
	var request []byte
	if x.GRPCService != "" {
		request = grpcwire.StringField(1, x.GRPCService)
	}
	raw, err := grpcwire.Unary(ctx, client, strings.TrimRight(target, "/")+"/grpc.health.v1.Health/Check", request)
	if err != nil {
		return local("grpc_health", "grpc_health_unavailable")
	}
	var status uint64
	found := false
	if err := grpcwire.Fields(raw, func(f grpcwire.Field) error {
		if f.Number == 1 {
			if found || f.Wire != 0 || f.NumberValue > 2 {
				return grpcwire.ErrMessage
			}
			status, found = f.NumberValue, true
		}
		return nil
	}); err != nil {
		return local("grpc_health", "invalid_grpc_health_response")
	}
	o.Stage, o.Connectivity = "grpc_health", true
	switch status {
	case 1:
		o.Outcome, o.Facts["grpc_health"] = "ok", "serving"
	case 2:
		o.Outcome, o.Code, o.Detail = "fail", "grpc_not_serving", "gRPC health service reports NOT_SERVING"
		o.Facts["grpc_health"] = "not_serving"
	default:
		o.Outcome, o.Facts["grpc_health"] = "unknown", "unknown"
	}
	return nil
}
