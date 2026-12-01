package outbox

import (
	"errors"
	"net/http"

	"github.com/WhitenWhiten/topophany/internal/client"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

type deliveryCredentials struct {
	http                *http.Client
	ca, token, tokenEnv string
	insecure            bool
}

func prepareDeliveryCredentials(ep client.Endpoint) (deliveryCredentials, error) {
	h, err := client.HTTP(ep)
	if err != nil {
		return deliveryCredentials{}, err
	}
	return deliveryCredentials{h, ep.CAFile, ep.Token, ep.TokenEnv, ep.AllowInsecure}, nil
}

// ReloadCredentials keeps URL-addressed receipts and authenticated collector
// identities. It stages every replacement transport before publishing the
// set together. Requests already in flight retain the credentials they used.
func (d *Delivery) ReloadCredentials(p client.Profile) error {
	if err := p.Validate(); err != nil {
		return err
	}
	if p.Project != d.Project {
		return errors.New("worker credentials project cannot change on reload")
	}
	byAddress := map[string]client.Endpoint{}
	for _, ep := range p.Servers {
		byAddress[ep.URL] = ep
		for _, address := range ep.AlternateURLs {
			byAddress[address] = ep
		}
	}
	next := make([]deliveryCredentials, len(d.destinations))
	identities := make([]string, len(d.destinations))
	for i := range d.destinations {
		dest := &d.destinations[i]
		ep, ok := byAddress[dest.endpoint.URL]
		if !ok {
			return errors.New("worker collector addresses changed; review and drain the outbox before changing destinations")
		}
		for _, address := range append([]string{dest.endpoint.URL}, dest.endpoint.AlternateURLs...) {
			configured, ok := byAddress[address]
			if !ok || configured.Token != ep.Token || configured.TokenEnv != ep.TokenEnv || configured.CAFile != ep.CAFile || configured.AllowInsecure != ep.AllowInsecure {
				return errors.New("worker collector aliases changed or no longer share credentials")
			}
			if configured.CollectorID != "" {
				if identities[i] != "" && identities[i] != configured.CollectorID {
					return errors.New("worker collector aliases changed identity")
				}
				identities[i] = configured.CollectorID
			}
			delete(byAddress, address)
		}
		if ep.TokenEnv != "" {
			if _, err := secure.SecretEnv(ep.TokenEnv); err != nil {
				return errors.New("worker credential environment variable is unavailable")
			}
		}
		cfg, err := prepareDeliveryCredentials(ep)
		if err != nil {
			return err
		}
		next[i] = cfg
	}
	if len(byAddress) != 0 {
		return errors.New("worker collector addresses changed; review and drain the outbox before changing destinations")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for i := range d.destinations {
		dest := &d.destinations[i]
		if identities[i] != "" && identities[i] != dest.collectorID || next[i].insecure != dest.credentials.insecure {
			return errors.New("worker collector identity or plaintext transport policy cannot change on reload")
		}
	}
	for i := range d.destinations {
		dest := &d.destinations[i]
		dest.credentials.http.CloseIdleConnections()
		dest.credentials = next[i]
	}
	d.credentialVersion++
	return nil
}
