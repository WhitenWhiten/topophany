package model

type PrometheusOptions struct {
	Metric               string            `json:"metric"`
	Labels               map[string]string `json:"labels,omitempty"`
	Min                  *float64          `json:"min,omitempty"`
	Max                  *float64          `json:"max,omitempty"`
	BasicAuthUserEnv     string            `json:"basic_auth_user_env,omitempty"`
	BasicAuthPasswordEnv string            `json:"basic_auth_password_env,omitempty"`
}
