// Copyright (c) Tailscale Inc & AUTHORS
// SPDX-License-Identifier: BSD-3-Clause

package plug

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"time"

	"tailscale.com/client/local"
	"tailscale.com/tsnet"
)

// startDNSListener starts a DNS packet forwarder on the tailnet
func startDNSListener(ctx context.Context, ts *tsnet.Server, lc *local.Client, hostname string, portMap *PortMapFlag) error {
	status, err := lc.Status(ctx)
	if err != nil {
		return fmt.Errorf("failed to get tailscale status: %w", err)
	}
	if len(status.TailscaleIPs) == 0 {
		return fmt.Errorf("no tailscale IPs available")
	}

	tsIP := status.TailscaleIPs[0]

	tsConn, err := ts.ListenPacket("udp", net.JoinHostPort(tsIP.String(), strconv.Itoa(portMap.In)))
	if err != nil {
		return fmt.Errorf("failed to listen on DNS port %d: %w", portMap.In, err)
	}
	defer tsConn.Close()

	slog.Info("forwarding DNS", "host", hostname, "port", portMap.In, "upstream", portMap.Out)

	upstreamAddr := fmt.Sprintf("127.0.0.1:%d", portMap.Out)

	return forwardDNS(ctx, tsConn, func(query []byte, client net.Addr) {
		handleDNSQuery(query, client, tsConn, upstreamAddr)
	})
}

func forwardDNS(ctx context.Context, conn net.PacketConn, handle func([]byte, net.Addr)) error {
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()

	buffer := make([]byte, 4096)
	for {
		n, client, err := conn.ReadFrom(buffer)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("read DNS query: %w", err)
		}
		// The next read can overwrite the packet before the handler runs.
		go handle(bytes.Clone(buffer[:n]), client)
	}
}

// handleDNSQuery forwards a DNS query to upstream and sends response back
func handleDNSQuery(query []byte, clientAddr net.Addr, tsConn net.PacketConn, upstreamAddr string) {
	upstreamConn, err := net.Dial("udp", upstreamAddr)
	if err != nil {
		slog.Error("failed to connect to upstream DNS", "error", err, "upstream", upstreamAddr)
		return
	}
	defer upstreamConn.Close()

	upstreamConn.SetDeadline(time.Now().Add(5 * time.Second))

	if _, err := upstreamConn.Write(query); err != nil {
		slog.Error("failed to write to upstream DNS", "error", err)
		return
	}

	response := make([]byte, 4096)
	n, err := upstreamConn.Read(response)
	if err != nil {
		slog.Error("failed to read from upstream DNS", "error", err)
		return
	}

	if _, err := tsConn.WriteTo(response[:n], clientAddr); err != nil {
		slog.Error("failed to write response to client", "error", err)
		return
	}

	slog.Debug("DNS query handled", "client", clientAddr, "size", n)
}
