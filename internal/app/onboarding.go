package app

import (
	"errors"
	"net/url"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
)

// websiteConfig prepares a reviewed local check; setup never contacts the target.
func websiteConfig(raw string, allowQuery bool) (model.Config, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Fragment != "" {
		return model.Config{}, errors.New("website requires an HTTP(S) URL without user information or a fragment")
	}
	if (u.RawQuery != "" || u.ForceQuery) && (!allowQuery || u.Scheme != "https") {
		return model.Config{}, errors.New("a URL query requires HTTPS and --allow-query")
	}
	c := model.Config{Schema: 1, Project: "website-monitor",
		Nodes:     []model.Node{{ID: "local", Name: "This machine", Kind: "host"}, {ID: "website", Name: u.Hostname(), Kind: "external"}},
		Observers: []model.Observer{{ID: "demo", Name: "This machine", Node: "local", Context: "local website monitoring"}},
		Endpoints: []model.Endpoint{{ID: "website", Node: "website", Address: raw, Network: "public"}},
		Services:  []model.Service{{ID: "website", Name: u.Hostname(), Node: "website", Endpoints: []string{"website"}}},
		Checks: []model.Check{{
			ID: "website-http", Name: "Website response", Observer: "demo", Endpoint: "website", Service: "website", Kind: "http", AvailabilityScope: "remote",
			HTTP: model.HTTPOptions{Status: []int{200, 201, 202, 203, 204, 205, 206, 207, 208, 226, 301, 302, 303, 307, 308}},
		}},
	}
	config.Defaults(&c)
	return c, config.Validate(c)
}
