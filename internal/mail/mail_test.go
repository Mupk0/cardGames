package mail

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"net"
	"net/mail"
	"strings"
	"testing"
	"time"
)

// mailServer accepts one letter without encryption and returns its address and what it has received.
func mailServer(t *testing.T) (addr string, received <-chan string) {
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
		reply("220 test")
		var all strings.Builder
		inData := false
		for lines := bufio.NewScanner(conn); lines.Scan(); {
			line := lines.Text()
			all.WriteString(line + "\r\n")
			switch {
			case inData:
				if line == "." {
					inData = false
					out <- all.String()
					reply("250 accepted")
				}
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

func TestSend(t *testing.T) {
	addr, received := mailServer(t)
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
	addr, received := mailServer(t)
	s, err := NewSMTP(addr, "", "", "game@example.com", "play.example.com")
	if err != nil {
		t.Fatal(err)
	}
	s.host = "mail.example.com" // the same server, but as if it were remote
	if err := s.Send(t.Context(), Message{To: "bob@example.com"}); err == nil || !strings.Contains(err.Error(), "encryption") {
		t.Errorf("error = %v", err)
	}
	select {
	case got := <-received:
		t.Errorf("sent %q", got)
	default:
	}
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
