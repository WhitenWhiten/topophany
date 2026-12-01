package importer

import (
	"fmt"
	"reflect"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
)

// Merge preserves existing definitions and only appends offline review
// candidates. A repeated import with the same source is idempotent.
func Merge(c, imported model.Config) (model.Config, error) {
	c = config.Clone(c)
	var err error
	c.Nodes, err = appendInventory(c.Nodes, imported.Nodes, func(v model.Node) string { return v.ID })
	if err != nil {
		return c, err
	}
	c.Services, err = appendInventory(c.Services, imported.Services, func(v model.Service) string { return v.ID })
	if err != nil {
		return c, err
	}
	c.Observers, err = appendInventory(c.Observers, imported.Observers, func(v model.Observer) string { return v.ID })
	if err != nil {
		return c, err
	}
	c.Checks, err = appendInventory(c.Checks, imported.Checks, func(v model.Check) string { return v.ID })
	if err != nil {
		return c, err
	}
	return c, config.Validate(c)
}

func appendInventory[T any](dst, incoming []T, id func(T) string) ([]T, error) {
	byID := make(map[string]T, len(dst)+len(incoming))
	for _, item := range dst {
		byID[id(item)] = item
	}
	for _, item := range incoming {
		key := id(item)
		if old, present := byID[key]; present {
			if !reflect.DeepEqual(item, old) {
				return nil, fmt.Errorf("inventory conflicts with existing ID %q", key)
			}
			continue
		}
		byID[key] = item
		dst = append(dst, item)
	}
	return dst, nil
}
