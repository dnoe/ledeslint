package main

import (
	"bufio"
	"strconv"
	"strings"
	"testing"
)

func TestReadMCPMessageArbitraryHeaderOrderAndLineCap(t *testing.T) {
	body := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	stream := "Content-Type: application/vscode-jsonrpc; charset=utf-8\r\n" +
		"Content-Length: " + strconv.Itoa(len(body)) + "\r\n\r\n" + body
	got, framed, err := readMCPMessage(bufio.NewReader(strings.NewReader(stream)))
	if err != nil {
		t.Fatalf("expected Content-Type-first header to succeed, got %v", err)
	}
	if !framed || string(got) != body {
		t.Fatalf("got framed=%v body=%q, want framed=true body=%q", framed, string(got), body)
	}

	// 17 headers must be rejected.
	var sb strings.Builder
	sb.WriteString("Content-Length: 2\r\n")
	for i := 0; i < 16; i++ {
		sb.WriteString("X-Extra: val\r\n")
	}
	sb.WriteString("\r\n{}")
	if _, _, err := readMCPMessage(bufio.NewReader(strings.NewReader(sb.String()))); err == nil {
		t.Fatal("expected 17 MCP headers to be rejected")
	}
}

func TestIsLoopbackHostIPv6WithPort(t *testing.T) {
	for _, h := range []string{"localhost", "localhost:8080", "127.0.0.1:8080", "::1", "[::1]:8080"} {
		if !isLoopbackHost(h) {
			t.Errorf("expected %q to be treated as loopback", h)
		}
	}
	for _, h := range []string{"api.ledeshook.dev", "example.com:443", "10.0.0.1:8080"} {
		if isLoopbackHost(h) {
			t.Errorf("expected %q NOT to be treated as loopback", h)
		}
	}
}
