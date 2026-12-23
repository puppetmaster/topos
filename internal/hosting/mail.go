package hosting

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"crypto/tls"
	"mime"
	"net"
	"net/smtp"
	"net/url"
	"strings"
	"time"
)

// Mailer : envoi d'un message texte.
type Mailer interface {
	Send(ctx context.Context, to, subject, body string) error
}

// SMTP : envoi par un serveur SMTP. URL : smtp://utilisateur:motdepasse@hôte:587
// (STARTTLS exigé) ou smtps://…:465 (TLS d'emblée).
type SMTP struct {
	u    *url.URL
	from string
}

// NewSMTP lit l'adresse du serveur et l'expéditeur.
func NewSMTP(rawURL, from string) (*SMTP, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "smtp" && u.Scheme != "smtps") || u.Hostname() == "" || u.Port() == "" {
		return nil, i18n.New("SMTP : adresse invalide (smtp://utilisateur:motdepasse@hôte:587 ou smtps://…:465)")
	}
	if from == "" || strings.ContainsAny(from, "\r\n") {
		return nil, i18n.New("SMTP : expéditeur manquant ou invalide")
	}
	return &SMTP{u: u, from: from}, nil
}

func (m *SMTP) Send(ctx context.Context, to, subject, body string) error {
	if strings.ContainsAny(to+subject, "\r\n") {
		return i18n.New("en-tête invalide")
	}
	msg := "From: " + m.from + "\r\nTo: " + to + "\r\nSubject: " + mime.QEncoding.Encode("utf-8", subject) +
		"\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\nDate: " +
		time.Now().Format(time.RFC1123Z) + "\r\n\r\n" + strings.ReplaceAll(body, "\n", "\r\n")
	host := m.u.Hostname()
	d := net.Dialer{Timeout: 15 * time.Second}
	var conn net.Conn
	var err error
	if m.u.Scheme == "smtps" {
		conn, err = (&tls.Dialer{NetDialer: &d, Config: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}}).DialContext(ctx, "tcp", m.u.Host)
	} else {
		conn, err = d.DialContext(ctx, "tcp", m.u.Host)
	}
	if err != nil {
		return err
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer func() { _ = c.Close() }()
	if m.u.Scheme == "smtp" {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return i18n.New("SMTP : le serveur ne propose pas STARTTLS")
		}
		if err := c.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	}
	if m.u.User != nil {
		pw, _ := m.u.User.Password()
		if err := c.Auth(smtp.PlainAuth("", m.u.User.Username(), pw, host)); err != nil {
			return i18n.Errorf("SMTP : authentification : %w", err)
		}
	}
	addr := m.from
	if i := strings.LastIndex(addr, "<"); i >= 0 {
		addr = strings.TrimSuffix(addr[i+1:], ">")
	}
	if err := c.Mail(addr); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte(msg)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}
