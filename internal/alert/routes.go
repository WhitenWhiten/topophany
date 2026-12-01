package alert

import (
	"errors"
	"slices"

	"github.com/WhitenWhiten/topophany/internal/model"
)

type checkRoute struct{ service, app, environment, node, group string }

func matches(allowed []string, value string) bool {
	return len(allowed) == 0 || slices.Contains(allowed, value)
}

func (r checkRoute) matches(w Webhook) bool {
	return (matches(w.Services, r.service) || w.IncludeUnbound && r.service == "") &&
		matches(w.Applications, r.app) && matches(w.Environments, r.environment) &&
		matches(w.Nodes, r.node) && matches(w.NodeGroups, r.group)
}

func routesFor(c model.Config) map[string]checkRoute {
	services := map[string]model.Service{}
	endpoints, observers, groups := map[string]string{}, map[string]string{}, map[string]string{}
	for _, service := range c.Services {
		services[service.ID] = service
	}
	for _, ep := range c.Endpoints {
		endpoints[ep.ID] = ep.Node
	}
	for _, observer := range c.Observers {
		observers[observer.ID] = observer.Node
	}
	for _, node := range c.Nodes {
		groups[node.ID] = node.Group
	}
	routes := make(map[string]checkRoute, len(c.Checks))
	for _, check := range c.Checks {
		route := checkRoute{service: check.Service, app: check.Application, environment: check.Environment, node: endpoints[check.Endpoint]}
		if service, ok := services[check.Service]; ok {
			route.app, route.environment = service.Application, service.Environment
			if route.node == "" {
				route.node = service.Node
			}
		}
		if check.External != nil {
			route.node = check.External.Node
		} else if check.Kind == "host" {
			route.node = observers[check.Observer]
		}
		route.group = groups[route.node]
		routes[check.ID] = route
	}
	return routes
}

func validateRouteSelectors(w Webhook, c model.Config) error {
	apps, nodes, groups, envs := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, app := range c.Applications {
		apps[app.ID] = true
	}
	for _, node := range c.Nodes {
		nodes[node.ID], groups[node.Group] = true, true
	}
	for _, service := range c.Services {
		envs[service.Environment] = true
	}
	for _, check := range c.Checks {
		envs[check.Environment] = true
	}
	for _, dimension := range []struct {
		values []string
		known  map[string]bool
	}{
		{w.Applications, apps}, {w.Environments, envs}, {w.Nodes, nodes}, {w.NodeGroups, groups},
		{w.Severities, map[string]bool{"info": true, "warning": true, "critical": true}},
	} {
		if len(dimension.values) > 128 {
			return errors.New("notification selector exceeds 128 values")
		}
		for i, value := range dimension.values {
			if value == "" || !dimension.known[value] || slices.Contains(dimension.values[:i], value) {
				return errors.New("notification selector values must be known, nonempty and unique")
			}
		}
	}
	return nil
}
