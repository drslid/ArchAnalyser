package mailer

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"testing"
)

func TestBuildWithAttachment(t *testing.T) {
	raw := build(Config{From: "aa@example.com", FromName: "ArchAnalyser"}, Message{
		To: "bob@example.com", Subject: "Architecture", Text: "hello", HTML: "<p>hello</p>",
		Attachments: []Attachment{{Name: "shop-é.xlsx", Type: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", Data: []byte("PK\x03\x04data")}},
	})
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	typ, params, _ := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if typ != "multipart/mixed" {
		t.Fatalf("top type %q", typ)
	}
	r := multipart.NewReader(msg.Body, params["boundary"])
	first, err := r.NextPart()
	if err != nil || !strings.HasPrefix(first.Header.Get("Content-Type"), "multipart/alternative") {
		t.Fatalf("first part: %v %q", err, first.Header.Get("Content-Type"))
	}
	att, err := r.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	if att.FileName() != "shop-é.xlsx" {
		t.Fatalf("file name %q", att.FileName())
	}
	if att.Header.Get("Content-Transfer-Encoding") != "base64" {
		t.Fatal("attachment must be base64")
	}
	body, _ := io.ReadAll(att)
	if !bytes.Contains(body, []byte("UEsDBGRhdGE=")) {
		t.Fatalf("attachment body %q", body)
	}
	if _, err := r.NextPart(); err != io.EOF {
		t.Fatalf("unexpected extra part: %v", err)
	}
}

func TestBuildWithoutAttachment(t *testing.T) {
	raw := build(Config{From: "aa@example.com"}, Message{To: "bob@example.com", Subject: "x", Text: "hello"})
	msg, _ := mail.ReadMessage(bytes.NewReader(raw))
	if typ, _, _ := mime.ParseMediaType(msg.Header.Get("Content-Type")); typ != "multipart/alternative" {
		t.Fatalf("type %q", typ)
	}
}
