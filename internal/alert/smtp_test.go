package alert

import (
	"bufio"
	"crypto/tls"
	"encoding/pem"
	"io"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSMTPNotificationUsesTLSAndOneEnvelope(t *testing.T) {
	fixture := httptest.NewTLSServer(nil)
	fixture.Close()
	listener, err := tls.Listen("tcp", "127.0.0.1:0", fixture.TLS.Clone())
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	messages := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		r := textproto.NewReader(bufio.NewReader(conn))
		_, _ = io.WriteString(conn, "220 fixture.example ESMTP\r\n")
		for _, cmd := range []struct{ starts, reply string }{
			{"EHLO ", "250 fixture.example\r\n"}, {"MAIL FROM:<from@example.invalid>", "250 ok\r\n"},
			{"RCPT TO:<to@example.invalid>", "250 ok\r\n"}, {"DATA", "354 continue\r\n"},
		} {
			line, err := r.ReadLine()
			if err != nil || !strings.HasPrefix(line, cmd.starts) {
				return
			}
			_, _ = io.WriteString(conn, cmd.reply)
		}
		b, err := r.ReadDotBytes()
		if err == nil {
			messages <- string(b)
			_, _ = io.WriteString(conn, "250 queued\r\n")
		}
	}()
	ca := filepath.Join(t.TempDir(), "smtp-ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: fixture.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	w := Webhook{Format: "smtp", URL: "smtps://" + listener.Addr().String(), SMTPFrom: "from@example.invalid", Recipient: "to@example.invalid", CAFile: ca}
	if err := validateMail(w); err != nil {
		t.Fatal(err)
	}
	if result, err := TestDelivery(t.Context(), w, "test"); err != nil || result.HTTPStatus != 204 {
		t.Fatal(result, err)
	}
	if got := <-messages; !strings.Contains(got, "Message-ID:") || !strings.Contains(got, "Topophany notification test") {
		t.Fatal("SMTP message did not include the test subject and delivery identity")
	}
}
