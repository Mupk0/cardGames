package mail

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"net"
	"net/http/httptest"
	"net/mail"
	"strings"
	"testing"
	"time"
)

// encrypted stands in what the server has received at the place where encryption has begun.
const encrypted = "(encrypted)\r\n"

type serverOptions struct {
	// cert is for encryption: from the start if implicitTLS is set, otherwise with STARTTLS. nil means none
	cert         *tls.Certificate
	implicitTLS  bool
	refusesLogin bool
}

// mailServer accepts one letter and returns its address and what it has received.
func mailServer(t *testing.T, opts serverOptions) (addr string, received <-chan string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	out := make(chan string, 1)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		reply := func(s string) { _, _ = io.WriteString(conn, s+"\r\n") }
		var all strings.Builder
		lines := bufio.NewScanner(conn)
		encrypt := func() {
			conn = tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{*opts.cert}})
			lines = bufio.NewScanner(conn)
			all.WriteString(encrypted)
		}
		if opts.implicitTLS {
			encrypt()
		}
		reply("220 test")
		inData := false
		for lines.Scan() {
			line := lines.Text()
			all.WriteString(line + "\r\n")
			switch {
			case inData:
				if line == "." {
					inData = false
					out <- all.String()
					reply("250 accepted")
				}
			case strings.HasPrefix(line, "EHLO") && opts.cert != nil && !opts.implicitTLS:
				reply("250-test\r\n250 STARTTLS")
			case line == "STARTTLS":
				reply("220 go on")
				encrypt()
			case strings.HasPrefix(line, "AUTH") && opts.refusesLogin:
				reply("535 wrong password")
			case strings.HasPrefix(line, "AUTH"):
				reply("235 welcome")
			case line == "DATA":
				inData = true
				reply("354 go on")
			case line == "QUIT":
				reply("221 bye")
				return
			default:
				reply("250 ok")
			}
		}
	}()
	return l.Addr().String(), out
}

// testCertificate returns a certificate for 127.0.0.1 and those who trust it.
func testCertificate(t *testing.T) (*tls.Certificate, *x509.CertPool) {
	t.Helper()
	s := httptest.NewTLSServer(nil)
	defer s.Close()
	trusted := x509.NewCertPool()
	trusted.AddCert(s.Certificate())
	return &s.TLS.Certificates[0], trusted
}

func wantNoLetter(t *testing.T, received <-chan string) {
	t.Helper()
	select {
	case got := <-received:
		t.Errorf("sent %q", got)
	default:
	}
}

// shortly returns a context that ends a test in which the client and the server wait for each other.
func shortly(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestPasswordAndLetterAreEncrypted(t *testing.T) {
	cert, trusted := testCertificate(t)
	for name, implicit := range map[string]bool{"STARTTLS": false, "port 465": true} {
		t.Run(name, func(t *testing.T) {
			addr, received := mailServer(t, serverOptions{cert: cert, implicitTLS: implicit})
			s, err := NewSMTP(addr, "player", "secret", "game@example.com", "play.example.com")
			if err != nil {
				t.Fatal(err)
			}
			s.tls.RootCAs = trusted
			if implicit {
				s.port = implicitTLSPort // the test cannot listen on it
			}
			if err := s.Send(shortly(t), Message{To: "bob@example.com", Body: "text"}); err != nil {
				t.Fatal(err)
			}
			open, secret, found := strings.Cut(<-received, encrypted)
			if !found {
				t.Fatalf("not encrypted: %q", open)
			}
			login := "AUTH PLAIN " + base64.StdEncoding.EncodeToString([]byte("\x00player\x00secret")) + "\r\n"
			for _, want := range []string{login, "MAIL FROM:<game@example.com>", "RCPT TO:<bob@example.com>", "DATA\r\n"} {
				if !strings.Contains(secret, want) || strings.Contains(open, want) {
					t.Errorf("%q must be sent, and only encrypted: open %q, encrypted %q", want, open, secret)
				}
			}
		})
	}
}

func TestLetterIsNotSentToWrongServer(t *testing.T) {
	cert, trusted := testCertificate(t)
	t.Run("unknown certificate", func(t *testing.T) {
		addr, received := mailServer(t, serverOptions{cert: cert})
		s, err := NewSMTP(addr, "player", "secret", "game@example.com", "play.example.com")
		if err != nil {
			t.Fatal(err)
		}
		var unknown *tls.CertificateVerificationError
		if err := s.Send(shortly(t), Message{To: "bob@example.com"}); !errors.As(err, &unknown) {
			t.Errorf("error = %v", err)
		}
		wantNoLetter(t, received)
	})
	t.Run("refused password", func(t *testing.T) {
		addr, received := mailServer(t, serverOptions{cert: cert, refusesLogin: true})
		s, err := NewSMTP(addr, "player", "secret", "game@example.com", "play.example.com")
		if err != nil {
			t.Fatal(err)
		}
		s.tls.RootCAs = trusted
		if err := s.Send(shortly(t), Message{To: "bob@example.com"}); err == nil || !strings.Contains(err.Error(), "535") {
			t.Errorf("error = %v", err)
		}
		wantNoLetter(t, received)
	})
}

func TestSend(t *testing.T) {
	addr, received := mailServer(t, serverOptions{})
	s, err := NewSMTP(addr, "", "", "Карты на двоих <game@example.com>", "play.example.com")
	if err != nil {
		t.Fatal(err)
	}
	body := strings.Repeat("Длинное письмо. ", 20) + "\nhttps://example.com/#reset=abc"
	if err := s.Send(t.Context(), Message{To: "bob@example.com", Subject: "Новый пароль", Body: body}); err != nil {
		t.Fatal(err)
	}
	got := <-received
	for _, want := range []string{"EHLO play.example.com\r\n", "MAIL FROM:<game@example.com>", "RCPT TO:<bob@example.com>"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
	_, data, _ := strings.Cut(got, "DATA\r\n")
	for line := range strings.Lines(data) {
		if len(line) > 200 {
			t.Errorf("the line is too long: %q", line)
		}
	}
	m, err := mail.ReadMessage(strings.NewReader(strings.TrimSuffix(data, ".\r\n")))
	if err != nil {
		t.Fatal(err)
	}
	if subject, err := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject")); err != nil || subject != "Новый пароль" {
		t.Errorf("subject = %q, %v", subject, err)
	}
	if from, err := m.Header.AddressList("From"); err != nil || from[0].Name != "Карты на двоих" {
		t.Errorf("from = %v, %v", from, err)
	}
	if text, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, m.Body)); err != nil || string(text) != body {
		t.Errorf("body = %q, %v", text, err)
	}
}

func TestSecretsAreNotSentWithoutEncryption(t *testing.T) {
	addr, received := mailServer(t, serverOptions{})
	s, err := NewSMTP(addr, "", "", "game@example.com", "play.example.com")
	if err != nil {
		t.Fatal(err)
	}
	s.host = "mail.example.com" // the same server, but as if it were remote
	if err := s.Send(t.Context(), Message{To: "bob@example.com"}); err == nil || !strings.Contains(err.Error(), "encryption") {
		t.Errorf("error = %v", err)
	}
	wantNoLetter(t, received)
}

func TestSilentServerDoesNotHoldSender(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0") // accepts connections, but says nothing
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	s, err := NewSMTP(l.Addr().String(), "", "", "game@example.com", "play.example.com")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if err := s.Send(ctx, Message{To: "bob@example.com"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v", err)
	}
}

func TestNewSMTPRejectsWrongAddresses(t *testing.T) {
	for _, tt := range [][2]string{{"mail.example.com", "game@example.com"}, {"mail.example.com:587", "nobody"}} {
		if _, err := NewSMTP(tt[0], "", "", tt[1], "play.example.com"); err == nil {
			t.Errorf("%v was accepted", tt)
		}
	}
}
