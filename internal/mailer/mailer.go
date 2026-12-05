// Package mailer sends notification e-mails over SMTP.
package mailer

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"time"

	"archanalyser/internal/secret"
)

// Config is the SMTP configuration (password sealed in settings).
type Config struct {
	Enabled  bool   `json:"enabled"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password,omitempty"`
	From     string `json:"from"`
	FromName string `json:"fromName"`
	Security string `json:"security"` // starttls | tls | none
}

// Message is one e-mail with a text and an HTML part, and optional attachments.
type Message struct {
	To          string
	Subject     string
	Text        string
	HTML        string
	Attachments []Attachment
}

// Attachment is a file joined to a message.
type Attachment struct {
	Name string
	Type string // MIME type
	Data []byte
}

func clean(s string) string { return strings.NewReplacer("\r", "", "\n", "").Replace(s) }

// Send delivers a message.
func Send(c Config, m Message) error {
	if !c.Enabled || c.Host == "" || c.From == "" {
		return errors.New("e-mail is not configured")
	}
	if strings.ContainsAny(m.To, "\r\n<>,;") || !strings.Contains(m.To, "@") {
		return errors.New("invalid recipient")
	}
	port := c.Port
	if port == 0 {
		port = 587
	}
	addr := net.JoinHostPort(c.Host, fmt.Sprint(port))
	from := clean(c.From)
	var conn net.Conn
	var err error
	dialer := &net.Dialer{Timeout: 15 * time.Second}
	if c.Security == "tls" {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12})
	} else {
		conn, err = dialer.Dial("tcp", addr)
	}
	if err != nil {
		return err
	}
	conn.SetDeadline(time.Now().Add(60 * time.Second))
	cl, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer cl.Close()
	if c.Security != "tls" && c.Security != "none" {
		if err := cl.StartTLS(&tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("STARTTLS: %w", err)
		}
	}
	if c.Username != "" {
		if err := cl.Auth(smtp.PlainAuth("", c.Username, c.Password, c.Host)); err != nil {
			return fmt.Errorf("authentication: %w", err)
		}
	}
	if err := cl.Mail(from); err != nil {
		return err
	}
	if err := cl.Rcpt(m.To); err != nil {
		return err
	}
	w, err := cl.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(build(c, m)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return cl.Quit()
}

func build(c Config, m Message) []byte {
	var b bytes.Buffer
	boundary := "aa-" + secret.Token(12)
	fromHeader := clean(c.From)
	if c.FromName != "" {
		fromHeader = mime.QEncoding.Encode("utf-8", clean(c.FromName)) + " <" + clean(c.From) + ">"
	}
	domain := "archanalyser.local"
	if i := strings.LastIndex(c.From, "@"); i >= 0 {
		domain = clean(c.From[i+1:])
	}
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%s@%s>\r\nMIME-Version: 1.0\r\n",
		fromHeader, clean(m.To), mime.QEncoding.Encode("utf-8", clean(m.Subject)), time.Now().Format(time.RFC1123Z), secret.Token(16), domain)
	mixed := ""
	if len(m.Attachments) > 0 {
		mixed = "aa-" + secret.Token(12)
		fmt.Fprintf(&b, "Content-Type: multipart/mixed; boundary=%q\r\n\r\n--%s\r\n", mixed, mixed)
	}
	fmt.Fprintf(&b, "Content-Type: multipart/alternative; boundary=%q\r\n\r\n", boundary)
	for _, part := range []struct{ typ, body string }{{"text/plain", m.Text}, {"text/html", m.HTML}} {
		if part.body == "" {
			continue
		}
		fmt.Fprintf(&b, "--%s\r\nContent-Type: %s; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n", boundary, part.typ)
		writeBase64(&b, []byte(part.body))
	}
	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	for _, a := range m.Attachments {
		name := clean(a.Name)
		typ := a.Type
		if typ == "" {
			typ = "application/octet-stream"
		}
		fmt.Fprintf(&b, "--%s\r\nContent-Type: %s\r\nContent-Disposition: %s\r\nContent-Transfer-Encoding: base64\r\n\r\n",
			mixed, mime.FormatMediaType(typ, map[string]string{"name": name}), mime.FormatMediaType("attachment", map[string]string{"filename": name}))
		writeBase64(&b, a.Data)
	}
	if mixed != "" {
		fmt.Fprintf(&b, "--%s--\r\n", mixed)
	}
	return b.Bytes()
}

func writeBase64(b *bytes.Buffer, data []byte) {
	enc := base64.StdEncoding.EncodeToString(data)
	for len(enc) > 76 {
		b.WriteString(enc[:76] + "\r\n")
		enc = enc[76:]
	}
	b.WriteString(enc + "\r\n")
}
