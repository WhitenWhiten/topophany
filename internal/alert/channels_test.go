package alert

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestNotificationFormatsAndProviderReceipts(t *testing.T) {
	for _, tc := range []struct{ format, expected, receipt string }{
		{"telegram", "chat_id", `{"ok":true}`}, {"bark", "device_key", `{"code":200}`},
		{"feishu", "msg_type", `{"code":0}`}, {"wecom", "msgtype", `{"errcode":0}`},
		{"dingtalk", "msgtype", `{"errcode":0}`}, {"gotify", "priority", `{"id":1}`},
		{"pushover", "user", `{"status":1}`}, {"pagerduty", "routing_key", `{"status":"success"}`},
	} {
		t.Run(tc.format, func(t *testing.T) {
			w := Webhook{URL: "https://example.invalid", Format: tc.format, Recipient: "42", Bearer: "synthetic-api-key"}
			req, err := w.request(t.Context(), Event{Kind: "incident.opened", Title: "Fixture", Text: "A message"}, "test", "instance")
			if err != nil {
				t.Fatal(err)
			}
			var payload map[string]any
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil || payload[tc.expected] == nil {
				t.Fatalf("format payload is missing %s: %v", tc.expected, err)
			}
			resp := &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.receipt))}
			if status, code := channelResult(tc.format, resp); status != 200 || code != "" {
				t.Fatal(status, code)
			}
		})
	}
	resp := &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":false,"description":"other text"}`))}
	if _, code := channelResult("telegram", resp); code != "notification_provider_rejected" {
		t.Fatal("provider rejection was reported as a successful send")
	}
}

func TestNotificationTemplateEscapesEventStrings(t *testing.T) {
	w := Webhook{URL: "https://example.invalid", Format: "json", JSONTemplate: `{"body":{{json .Text}},"key":{{json .EventKey}}}`}
	req, err := w.request(t.Context(), Event{Kind: "notification.test", Text: "a quoted \"value\""}, "test", "instance")
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]string
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body["body"] != "a quoted \"value\"" || body["key"] == "" {
		t.Fatal(body, err)
	}
}
