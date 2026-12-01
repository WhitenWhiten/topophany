package management

import (
	"crypto/tls"
	"errors"
	"maps"
	"time"
)

func controllerCertificate(p ControllerPolicy) (*tls.Certificate, error) {
	key, err := ReadLocal(p.Key, 1<<20, false, true)
	if err != nil {
		return nil, err
	}
	cert, err := ReadLocal(p.Cert, 1<<20, false, false)
	if err != nil {
		return nil, err
	}
	pair, err := tls.X509KeyPair(cert, key)
	return &pair, err
}

// restoreInventory carries sequence floors across registration changes. Removing
// an installation revokes its pending command and drops its status. Restoring
// that identity later can only issue new commands with fresh sessions.
func (c *Controller) restoreInventory(previous map[string]NodeRecord, restart bool) (bool, error) {
	changed := false
	for id := range c.state.Nodes {
		if _, known := previous[id]; !known {
			changed = true
		}
	}
	for id, old := range previous {
		if active, ok := c.state.Nodes[id]; ok {
			if active.Registration != old.Registration {
				return false, errors.New("installation_identity_changed")
			}
			if restart {
				old.Received = time.Time{}
			}
			c.state.Nodes[id] = old
			continue
		}
		floor := NodeRecord{Registration: old.Registration, Sequence: old.Sequence, Generation: old.Generation, UpdateGeneration: old.UpdateGeneration}
		if c.retired == nil {
			c.retired = make(map[string]NodeRecord)
		}
		c.retired[id] = floor
		changed = changed || floor != old
	}
	return changed, nil
}

// ReloadPolicy stages the inventory, keys, certificate and authorization before
// publishing them. ID, epoch and data directory identify the durable controller.
func (c *Controller) ReloadPolicy(p ControllerPolicy, configure func(*Controller) error) error {
	c.policyMu.Lock()
	defer c.policyMu.Unlock()
	if !p.Enabled {
		c.disabled = true
		c.Policy.Enabled = false
		return nil
	}
	next, err := prepareController(p)
	if err != nil {
		return err
	}
	p = next.Policy
	if p.ID != c.Policy.ID || p.Epoch != c.Policy.Epoch || p.Data != c.Policy.Data || p.Listen != c.Policy.Listen {
		return errors.New("controller identity, data directory or listener changed")
	}
	var pair *tls.Certificate
	if c.certificate.Load() != nil || p.Cert != "" || p.Key != "" {
		if pair, err = controllerCertificate(p); err != nil {
			return err
		}
	}
	if configure != nil {
		if err := configure(next); err != nil {
			return err
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.failed {
		return errors.New("control_storage_requires_recovery")
	}
	_, err = next.restoreInventory(c.persistedNodes(), false)
	if err != nil {
		return err
	}
	next.state.Blobs = maps.Clone(c.state.Blobs)
	next.pruneBlobs()
	previous, retired := c.state, c.retired
	c.state, c.retired = next.state, next.retired
	c.actor, c.actorInstallation = "local-reload", ""
	if err = c.save(); err != nil && !CheckpointCommitted(err) {
		c.state, c.retired = previous, retired
		return err
	}
	c.disabled = false
	c.Policy, c.key, c.private, c.VerifyUpdate = p, next.key, next.private, next.VerifyUpdate
	c.authMu.Lock()
	c.auth = next.auth
	c.authMu.Unlock()
	if pair != nil {
		c.certificate.Store(pair)
	}
	active := map[string]bool{}
	for _, principal := range next.auth {
		active[managementRateKey(principal)] = true
	}
	for key := range c.rates {
		if !active[key] {
			delete(c.rates, key)
		}
	}
	return err
}
