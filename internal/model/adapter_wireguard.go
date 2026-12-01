package model

// WireGuardOptions is the software-specific view of the legacy flat adapter configuration.
type WireGuardOptions struct {
	Peer                     string   `json:"peer"`
	Interface                string   `json:"interface"`
	ExpectedAllowedIPs       []string `json:"expected_allowed_ips,omitempty"`
	ExpectedKeepaliveSeconds *int     `json:"expected_keepalive_seconds,omitempty"`
}

func (a AdapterOptions) WireGuard() WireGuardOptions {
	return WireGuardOptions{Peer: a.Peer, Interface: a.Interface, ExpectedAllowedIPs: a.ExpectedAllowedIPs, ExpectedKeepaliveSeconds: a.ExpectedKeepaliveSeconds}
}
