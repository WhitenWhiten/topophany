package alert

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"text/template"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

func validateFormat(w Webhook) error {
	if w.Format == "smtp" {
		return validateMail(w)
	}
	if w.SMTPFrom != "" || w.SMTPUserEnv != "" {
		return errors.New("SMTP options require smtp format")
	}
	if w.Recipient != "" && w.RecipientEnv != "" || len(w.Recipient) > 256 || secure.Text(w.Recipient) != w.Recipient || w.RecipientEnv != "" && !config.SecretEnvName(w.RecipientEnv) {
		return errors.New("invalid or conflicting recipient fields")
	}
	if (w.Format == "telegram" || w.Format == "pushover") && w.Recipient == "" && w.RecipientEnv == "" {
		return errors.New("format requires recipient or recipient_env")
	}
	if (w.Format == "pushover" || w.Format == "pagerduty") && w.Bearer == "" && w.BearerEnv == "" {
		return errors.New("format requires its API key in bearer or bearer_env")
	}
	if w.JSONTemplate != "" {
		if w.Format != "json" || len(w.JSONTemplate) > 4096 {
			return errors.New("json_template requires JSON format and at most 4096 bytes")
		}
		if _, err := parseJSONTemplate(w.JSONTemplate); err != nil {
			return errors.New("invalid notification JSON template")
		}
	}
	return nil
}

func parseJSONTemplate(raw string) (*template.Template, error) {
	return template.New("notification").Option("missingkey=error").Funcs(template.FuncMap{"json": func(v any) (string, error) {
		b, err := json.Marshal(v)
		return string(b), err
	}}).Parse(raw)
}

type templateOutput struct{ buffer bytes.Buffer }

func (w *templateOutput) Write(p []byte) (int, error) {
	if w.buffer.Len()+len(p) > 16<<10 {
		return 0, errors.New("notification template output too large")
	}
	return w.buffer.Write(p)
}

func (w Webhook) renderTemplate(e Event, project, instance string) ([]byte, error) {
	tmpl, err := parseJSONTemplate(w.JSONTemplate)
	if err != nil {
		return nil, err
	}
	data := struct {
		Event
		Project, Collector, EventKey string
	}{e, project, instance, EventKey(e, project)}
	var buf templateOutput
	if err := tmpl.Execute(&buf, data); err != nil || !json.Valid(buf.buffer.Bytes()) {
		return nil, errors.New("notification template did not produce bounded JSON")
	}
	return buf.buffer.Bytes(), nil
}

func (w Webhook) channelBody(e Event, project, instance, title, text string) ([]byte, error) {
	recipient := w.Recipient
	if w.RecipientEnv != "" {
		var err error
		if recipient, err = secure.SecretEnv(w.RecipientEnv); err != nil || len(recipient) > 256 || secure.Text(recipient) != recipient {
			return nil, errors.New("notification recipient unavailable")
		}
	}
	message := title + "\n" + text
	var payload map[string]any
	switch w.Format {
	case "telegram":
		var chat any = recipient
		if id, err := strconv.ParseInt(recipient, 10, 64); err == nil {
			chat = id
		} else if !strings.HasPrefix(recipient, "@") {
			return nil, errors.New("Telegram recipient must be a chat ID or channel name")
		}
		payload = map[string]any{"chat_id": chat, "text": clip(message, 4000)}
	case "bark":
		payload = map[string]any{"title": title, "body": clip(text, 2048), "group": project}
		if recipient != "" {
			payload["device_key"] = recipient
		}
	case "feishu":
		payload = map[string]any{"msg_type": "text", "content": map[string]string{"text": strings.ReplaceAll(message, "<", "‹")}}
	case "wecom", "dingtalk":
		payload = map[string]any{"msgtype": "text", "text": map[string]string{"content": clip(message, 1800)}}
	case "gotify":
		payload = map[string]any{"title": title, "message": text, "priority": 5}
	case "pushover":
		payload = map[string]any{"token": w.Bearer, "user": recipient, "title": clip(title, 200), "message": clip(text, 1000)}
	case "pagerduty":
		action, scope := "trigger", e.Observer
		if e.Incident != nil {
			scope = e.Incident.Scope
		}
		if e.Kind == "incident.closed" || e.Kind == "observer.back" {
			action = "resolve"
		}
		payload = map[string]any{"routing_key": w.Bearer, "event_action": action, "dedup_key": secure.Hash(project + "\x00" + scope)}
		if action == "trigger" {
			severity := "critical"
			if e.Incident != nil && strings.HasSuffix(scope, "/policy") {
				severity = "warning"
			}
			payload["payload"] = map[string]string{"summary": clip(message, 1000), "source": instance, "severity": severity}
		}
	default:
		return nil, errors.New("unsupported notification format")
	}
	return json.Marshal(payload)
}

func channelResult(format string, response *http.Response) (int, string) {
	status := response.StatusCode
	if status/100 != 2 || !requiresProviderReceipt(format) {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return status, ""
	}
	// Provider messages are untrusted and may repeat a request's token. Only
	// the bounded success indicators determine the delivery result.
	var receipt struct {
		OK         *bool `json:"ok"`
		Code       *int  `json:"code"`
		StatusCode *int  `json:"StatusCode"`
		ErrorCode  *int  `json:"errcode"`
		Status     *int  `json:"status"`
	}
	b, err := io.ReadAll(io.LimitReader(response.Body, 16385))
	if err != nil || len(b) > 16384 || json.Unmarshal(b, &receipt) != nil {
		return status, "notification_receipt_invalid"
	}
	got, want := receipt.ErrorCode, 0
	switch format {
	case "telegram":
		if receipt.OK != nil && *receipt.OK {
			return status, ""
		}
		got = nil
	case "feishu":
		got = receipt.Code
		if got == nil {
			got = receipt.StatusCode
		}
	case "bark":
		got, want = receipt.Code, 200
	case "pushover":
		got, want = receipt.Status, 1
	}
	if got != nil && *got == want {
		return status, ""
	}
	return status, "notification_provider_rejected"
}

func requiresProviderReceipt(format string) bool {
	switch format {
	case "telegram", "bark", "feishu", "wecom", "dingtalk", "pushover":
		return true
	}
	return false
}
