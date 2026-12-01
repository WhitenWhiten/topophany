package alert

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/netip"
	"net/smtp"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

func smtpURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || (u.Scheme != "smtp" && u.Scheme != "smtps") || u.Hostname() == "" || u.User != nil || u.Path != "" || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, errors.New("SMTP URL requires smtp:// or smtps:// with only a host and optional port")
	}
	if u.Port() != "" {
		if port, err := strconv.ParseUint(u.Port(), 10, 16); err != nil || port == 0 {
			return nil, errors.New("invalid SMTP port")
		}
	}
	return u, nil
}

func mailboxes(raw string) ([]string, error) {
	if len(raw) > 1024 {
		return nil, errors.New("SMTP recipient list exceeds its budget")
	}
	values := strings.Split(raw, ",")
	if len(values) > 8 {
		return nil, errors.New("SMTP accepts at most eight recipients")
	}
	for i, value := range values {
		value = strings.TrimSpace(value)
		a, err := mail.ParseAddress(value)
		if err != nil || a.Name != "" || a.Address != value || !validBearer(value) || len(value) > 254 {
			return nil, errors.New("SMTP addresses must be bare printable mailboxes")
		}
		values[i] = value
	}
	return values, nil
}

func validateMail(w Webhook) error {
	if w.ProxyURL != "" || w.AllowInsecure || w.JSONTemplate != "" || w.SigningSecretEnv != "" || len(w.Headers) != 0 {
		return errors.New("SMTP uses its own TLS transport and MIME envelope")
	}
	from, err := mailboxes(w.SMTPFrom)
	if err != nil || len(from) != 1 || from[0] != w.SMTPFrom {
		return errors.New("SMTP requires a single smtp_from mailbox")
	}
	if (w.Recipient == "") == (w.RecipientEnv == "") {
		return errors.New("SMTP needs recipient or recipient_env")
	}
	if w.Recipient != "" {
		if _, err := mailboxes(w.Recipient); err != nil {
			return err
		}
	}
	if w.RecipientEnv != "" && !config.SecretEnvName(w.RecipientEnv) || w.SMTPUserEnv != "" && !config.SecretEnvName(w.SMTPUserEnv) {
		return errors.New("invalid SMTP environment variable name")
	}
	if (w.SMTPUserEnv != "") != (w.Bearer != "" || w.BearerEnv != "") {
		return errors.New("authenticated SMTP needs smtp_user_env and bearer or bearer_env")
	}
	return nil
}

func (w Webhook) postMail(ctx context.Context, e Event, project string) (int, string) {
	if err := w.sendMail(ctx, e, project); err != nil {
		var reply *textproto.Error
		if errors.As(err, &reply) {
			if reply.Code/100 == 5 {
				return 400, ""
			}
			if reply.Code/100 == 4 {
				return 503, ""
			}
		}
		return 0, secure.ErrorCode(err)
	}
	return 204, ""
}

func (w Webhook) sendMail(parent context.Context, e Event, project string) error {
	u, err := smtpURL(w.URL)
	if err != nil {
		return err
	}
	recipients := w.Recipient
	if w.RecipientEnv != "" {
		if recipients, err = secure.SecretEnv(w.RecipientEnv); err != nil {
			return err
		}
	}
	to, err := mailboxes(recipients)
	if err != nil {
		return err
	}
	tc, err := alertTLS(w.CAFile)
	if err != nil {
		return err
	}
	tc.ServerName = u.Hostname()
	port := u.Port()
	if port == "" {
		port = "587"
		if u.Scheme == "smtps" {
			port = "465"
		}
	}
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	dialer := &net.Dialer{}
	dial := dialer.DialContext
	if !w.AllowPrivate {
		literal, _ := netip.ParseAddr(tc.ServerName)
		dial = publicWebhookDial(literal)
	}
	raw, err := dial(ctx, "tcp", net.JoinHostPort(tc.ServerName, port))
	if err != nil {
		return err
	}
	defer raw.Close()
	deadline, _ := ctx.Deadline()
	_ = raw.SetDeadline(deadline)
	stop := context.AfterFunc(ctx, func() { _ = raw.Close() })
	defer stop()
	conn := raw
	if u.Scheme == "smtps" {
		conn = tls.Client(raw, tc)
	}
	c, err := smtp.NewClient(conn, tc.ServerName)
	if err != nil {
		return err
	}
	defer c.Close()
	if u.Scheme == "smtp" {
		if err := c.StartTLS(tc); err != nil {
			return err
		}
	}
	if w.SMTPUserEnv != "" {
		user, err := secure.SecretEnv(w.SMTPUserEnv)
		if err != nil || !validBearer(user) {
			return errors.New("SMTP username unavailable")
		}
		if err := c.Auth(smtp.PlainAuth("", user, w.Bearer, tc.ServerName)); err != nil {
			return err
		}
	}
	if err := c.Mail(w.SMTPFrom); err != nil {
		return err
	}
	for _, address := range to {
		if err := c.Rcpt(address); err != nil {
			return err
		}
	}
	writer, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write(mailMessage(w.SMTPFrom, to, e, project)); err != nil {
		return err
	}
	return writer.Close()
}

func mailMessage(from string, to []string, e Event, project string) []byte {
	var b bytes.Buffer
	line := strings.NewReplacer("\r", " ", "\n", " ").Replace(clip(e.Title, 200))
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nMessage-ID: <%s@topophany.invalid>\r\n", from, strings.Join(to, ",\r\n "), mime.QEncoding.Encode("utf-8", line), EventKey(e, project))
	fmt.Fprintf(&b, "Date: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n", time.Now().Format(time.RFC1123Z))
	w := quotedprintable.NewWriter(&b)
	_, _ = w.Write([]byte(clip(e.Text, maxText)))
	_ = w.Close()
	return b.Bytes()
}
