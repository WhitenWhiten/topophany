package config

import (
	"errors"
	"net/url"
	"strings"

	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

func ValidateGRPCHealth(c model.Config, x model.Check) error {
	target := Target(c, x)
	u, err := url.Parse(target)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		(u.Scheme != "https" && u.Scheme != "http") || (u.Path != "" && u.Path != "/") || u.RawPath != "" {
		return errors.New("grpc-health requires an HTTP(S) origin")
	}
	if len(x.GRPCService) > 256 || secure.Text(x.GRPCService) != x.GRPCService || strings.TrimSpace(x.GRPCService) != x.GRPCService {
		return errors.New("invalid gRPC health service name")
	}
	return nil
}
