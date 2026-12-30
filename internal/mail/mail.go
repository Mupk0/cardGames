// Package mail sends letters over SMTP.
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"github.com/Mupk0/cardGames/internal/util"
)

// Message is a letter in plain text.
type Message struct {
	To      string // an address without a name
	Subject string
	Body    string
}

// Sender delivers letters.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// Log writes letters to the log of the server instead of sending them. Only for development: letters have
// secret links.
type Log struct{}

// Send writes the letter to the log.
func (Log) Send(ctx context.Context, m Message) error {
	util.LogInfoContext(ctx, "SMTP_ADDR is not set, so the letter is not sent", "to", m.To, "subject", m.Subject, "body", m.Body)
	return nil
}

// implicitTLSPort is the port where the connection is encrypted from the start; on others STARTTLS is used.
const implicitTLSPort = "465"

// SMTP sends letters through a mail server.
type SMTP struct {
	addr, host, port   string
	username, password string
	hello              string
	from               *mail.Address
	tls                *tls.Config
}

// NewSMTP returns a sender for the mail server at addr (host:port). Without a username it does not sign in.
// hello is the domain by which the game introduces itself: "localhost" looks like spam.
func NewSMTP(addr, username, password, from, hello string) (*SMTP, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("address of the mail server: %w", err)
	}
	sender, err := mail.ParseAddress(from)
	if err != nil {
		return nil, fmt.Errorf("address of the sender: %w", err)
	}
	return &SMTP{
		addr: addr, host: host, port: port, username: username, password: password, hello: hello, from: sender,
		tls: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12},
	}, nil
}

// Send delivers the letter to the mail server before ctx ends.
func (s *SMTP) Send(ctx context.Context, m Message) error {
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", s.addr)
	if err != nil {
		return fmt.Errorf("connect to the mail server: %w", err)
	}
	defer func() { _ = conn.Close() }()
	// net/smtp knows nothing about contexts
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
	defer stop()

	server := conn
	if s.port == implicitTLSPort {
		server = tls.Client(conn, s.tls)
	}
	if err := s.deliver(server, m); err != nil {
		return fmt.Errorf("send a letter: %w", errors.Join(err, ctx.Err()))
	}
	return nil
}

func (s *SMTP) deliver(conn net.Conn, m Message) error {
	c, err := smtp.NewClient(conn, s.host)
	if err != nil {
		return err
	}
	if err := c.Hello(s.hello); err != nil {
		return err
	}
	if s.port != implicitTLSPort {
		if ok, _ := c.Extension("STARTTLS"); ok {
			if err := c.StartTLS(s.tls); err != nil {
				return err
			}
		} else if !isLocal(s.host) {
			return errors.New("the mail server does not support encryption")
		}
	}
	if s.username != "" {
		if err := c.Auth(smtp.PlainAuth("", s.username, s.password, s.host)); err != nil {
			return err
		}
	}
	if err := c.Mail(s.from.Address); err != nil {
		return err
	}
	if err := c.Rcpt(m.To); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(s.format(m, time.Now())); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	_ = c.Quit() // the letter is already accepted
	return nil
}

func isLocal(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

// format returns the letter with its headers. The text is in base64, because mail servers may not accept
// long lines or letters outside ASCII.
func (s *SMTP) format(m Message, now time.Time) []byte {
	_, domain, _ := strings.Cut(s.from.Address, "@")
	var b bytes.Buffer
	for _, h := range [][2]string{
		{"From", s.from.String()},
		{"To", (&mail.Address{Address: m.To}).String()},
		{"Subject", mime.QEncoding.Encode("utf-8", m.Subject)},
		{"Date", now.Format(time.RFC1123Z)},
		{"Message-ID", "<" + rand.Text() + "@" + domain + ">"},
		{"Auto-Submitted", "auto-generated"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"},
		{"Content-Transfer-Encoding", "base64"},
	} {
		b.WriteString(h[0] + ": " + h[1] + "\r\n")
	}
	b.WriteString("\r\n")
	const lineLength = 76
	text := base64.StdEncoding.EncodeToString([]byte(m.Body))
	for len(text) > lineLength {
		b.WriteString(text[:lineLength] + "\r\n")
		text = text[lineLength:]
	}
	b.WriteString(text + "\r\n")
	return b.Bytes()
}
