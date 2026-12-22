package main

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestConcurrentDNSQueries(t *testing.T) {
	listener, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	client, err := net.Dial("udp4", listener.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	packets := make(chan []byte, 2)
	done := make(chan error, 1)
	go func() { done <- forwardDNS(ctx, listener, func(packet []byte, _ net.Addr) { packets <- packet }) }()
	// Keep both packets until the second read has reused the receive buffer.
	var received [][]byte
	for _, query := range []string{"first", "other"} {
		if _, err := client.Write([]byte(query)); err != nil {
			t.Fatal(err)
		}
		select {
		case packet := <-packets:
			received = append(received, packet)
		case err := <-done:
			t.Fatalf("DNS listener stopped early: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if string(received[0]) != "first" || string(received[1]) != "other" {
		t.Fatalf("received %q", received)
	}
}
