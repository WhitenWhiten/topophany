package api

import (
	"net/http"
	"slices"
	"time"

	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/view"
)

type productAvailability struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Environment string    `json:"environment,omitempty"`
	Health      string    `json:"health"`
	Incidents   int       `json:"open_incidents"`
	Since       time.Time `json:"incident_since,omitzero"`
}

func (s *Server) productStatus(w http.ResponseWriter, r *http.Request, a authority) {
	if s.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "storage_unavailable")
		return
	}
	if !s.lockReadGeneration(w, a.gen) {
		return
	}
	now := s.Now().UTC()
	// Build from the same evidence as the viewer and project only the
	// public status fields. The product board's lines contain infrastructure.
	snapshot := s.buildSnapshot(a.gen, "", now)
	if s.Ledger != nil {
		snapshot.Ledger = s.Ledger.Recent("", now)
	}
	s.reloadMu.RUnlock()
	services := make([]model.Service, 0, len(snapshot.Topology.Services))
	for _, service := range snapshot.Topology.Services {
		if slices.Contains(a.Products, service.Application) {
			services = append(services, service)
		}
	}
	snapshot.Topology.Services = services
	products := []productAvailability{}
	seen := map[string]bool{}
	for _, product := range (view.View{Snapshot: snapshot, Now: now}).Products().Products {
		if slices.Contains(a.Products, product.ID) {
			products = append(products, productAvailability{product.ID, product.Name, product.Environment, product.Health, product.Incidents, product.Since})
			seen[product.ID] = true
		}
	}
	for _, app := range snapshot.Topology.Applications {
		if slices.Contains(a.Products, app.ID) && !seen[app.ID] {
			products = append(products, productAvailability{ID: app.ID, Name: app.Name, Health: "unknown"})
		}
	}
	writeJSON(w, http.StatusOK, struct {
		Schema      int                   `json:"schema"`
		GeneratedAt time.Time             `json:"generated_at"`
		Products    []productAvailability `json:"products"`
	}{1, now, products})
}
