package model

type ProxyStatsOptions struct {
	Counter string  `json:"counter"`
	Min     *uint64 `json:"min,omitempty"`
	Max     *uint64 `json:"max,omitempty"`
}
