package proxy

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"strings"

	"golang.org/x/net/dns/dnsmessage"
	"tailscale.com/ipn/ipnstate"
)

func (d *tailnetDialer) Dial(ctx context.Context, network, addr string) (net.Conn, error) {
	resolvedAddr, resolved, err := d.resolveAddr(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	if !resolved {
		slog.Debug("dialing through tailnet with original host",
			slog.String("network", network),
			slog.String("addr", addr),
		)
		return d.ts.Dial(ctx, network, addr)
	}
	slog.Debug("dialing through tailnet",
		slog.String("network", network),
		slog.String("addr", addr),
		slog.String("resolved_addr", resolvedAddr),
	)
	return d.ts.Dial(ctx, network, resolvedAddr)
}

func (d *tailnetDialer) resolveAddr(ctx context.Context, network, addr string) (resolvedAddr string, resolved bool, err error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", false, err
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return net.JoinHostPort(ip.String(), port), true, nil
	}

	status, err := d.lc.Status(ctx)
	if err != nil {
		slog.Debug("tailnet status lookup failed", slog.String("host", host), slog.Any("error", err))
	}
	ips := lookupMagicDNS(status, network, host)
	if len(ips) == 0 {
		ips, err = d.lookupIP(ctx, network, host)
	}
	if err != nil {
		if isStrictTailnetHost(status, host) {
			return "", false, fmt.Errorf("tailnet DNS lookup for %q: %w", host, err)
		}
		slog.Debug("tailnet DNS lookup failed; falling back to normal tsnet dial",
			slog.String("host", host),
			slog.Any("error", err),
		)
		return "", false, nil
	}
	if len(ips) == 0 {
		if isStrictTailnetHost(status, host) {
			return "", false, fmt.Errorf("tailnet DNS lookup for %q returned no addresses", host)
		}
		return "", false, nil
	}

	resolvedAddr = net.JoinHostPort(ips[0].String(), port)
	slog.Debug("tailnet DNS resolved",
		slog.String("host", host),
		slog.String("network", network),
		slog.String("resolved_addr", resolvedAddr),
	)
	return resolvedAddr, true, nil
}

func lookupMagicDNS(status *ipnstate.Status, network, host string) []netip.Addr {
	if status == nil {
		return nil
	}
	hostKey := dnsMapKey(host)
	var ips []netip.Addr
	addPeerIPs := func(peer *ipnstate.PeerStatus) {
		if peer == nil || !peerMatchesHost(status, peer, hostKey) {
			return
		}
		for _, ip := range peer.TailscaleIPs {
			if ipMatchesNetwork(network, ip) {
				ips = append(ips, ip)
			}
		}
	}

	addPeerIPs(status.Self)
	for _, peer := range status.Peer {
		addPeerIPs(peer)
	}
	if len(ips) == 0 {
		return nil
	}

	slog.Debug("tailnet status resolved",
		slog.String("host", host),
		slog.String("network", network),
		slog.String("ips", fmt.Sprint(ips)),
	)
	return ips
}

func peerMatchesHost(status *ipnstate.Status, peer *ipnstate.PeerStatus, hostKey string) bool {
	if hostKey == "" {
		return false
	}
	dns, host := dnsMapKey(peer.DNSName), dnsMapKey(peer.HostName)
	if hostKey == dns || hostKey == host {
		return true
	}
	suffix := magicDNSSuffix(status)
	if suffix == "" {
		return false
	}
	return hostKey == strings.TrimSuffix(dns, "."+suffix) ||
		hostKey == strings.TrimSuffix(host, "."+suffix) ||
		(host != "" && hostKey == host+"."+suffix)
}

func magicDNSSuffix(status *ipnstate.Status) string {
	if status == nil || status.CurrentTailnet == nil {
		return ""
	}
	return dnsMapKey(status.CurrentTailnet.MagicDNSSuffix)
}

func isStrictTailnetHost(status *ipnstate.Status, host string) bool {
	key := dnsMapKey(host)
	suffix := magicDNSSuffix(status)
	return !strings.Contains(key, ".") || strings.HasSuffix(key, ".ts.net") ||
		(suffix != "" && (key == suffix || strings.HasSuffix(key, "."+suffix)))
}

func dnsMapKey(name string) string {
	return strings.ToLower(strings.TrimSuffix(name, "."))
}

func ipMatchesNetwork(network string, ip netip.Addr) bool {
	switch {
	case strings.HasSuffix(network, "4"):
		return ip.Is4()
	case strings.HasSuffix(network, "6"):
		return ip.Is6()
	default:
		return true
	}
}

func (d *tailnetDialer) lookupIP(ctx context.Context, network, host string) ([]netip.Addr, error) {
	var ips []netip.Addr
	var errs []error
	for _, queryType := range queryTypesForNetwork(network) {
		response, resolvers, err := d.lc.QueryDNS(ctx, dnsQueryName(host), queryType)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s query: %w", queryType, err))
			continue
		}
		queryIPs, err := parseDNSIPs(response, queryType)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s response: %w", queryType, err))
			continue
		}
		slog.Debug("tailnet DNS query complete",
			slog.String("host", host),
			slog.String("type", queryType),
			slog.Int("answers", len(queryIPs)),
			slog.String("resolvers", fmt.Sprint(resolvers)),
		)
		ips = append(ips, queryIPs...)
	}
	if len(ips) > 0 {
		return ips, nil
	}
	return nil, errors.Join(errs...)
}

func dnsQueryName(host string) string {
	if strings.HasSuffix(host, ".") {
		return host
	}
	return host + "."
}

func queryTypesForNetwork(network string) []string {
	if strings.HasSuffix(network, "4") {
		return []string{"A"}
	}
	if strings.HasSuffix(network, "6") {
		return []string{"AAAA"}
	}
	return []string{"A", "AAAA"}
}

func parseDNSIPs(response []byte, queryType string) ([]netip.Addr, error) {
	var parser dnsmessage.Parser
	header, err := parser.Start(response)
	if err != nil {
		return nil, err
	}
	if header.RCode != dnsmessage.RCodeSuccess {
		return nil, fmt.Errorf("rcode %v", header.RCode)
	}
	if err := parser.SkipAllQuestions(); err != nil {
		return nil, err
	}

	var ips []netip.Addr
	for {
		answerHeader, err := parser.AnswerHeader()
		if errors.Is(err, dnsmessage.ErrSectionDone) {
			return ips, nil
		}
		if err != nil {
			return nil, err
		}

		switch {
		case queryType == "A" && answerHeader.Type == dnsmessage.TypeA:
			answer, err := parser.AResource()
			if err != nil {
				return nil, err
			}
			ips = append(ips, netip.AddrFrom4(answer.A))
		case queryType == "AAAA" && answerHeader.Type == dnsmessage.TypeAAAA:
			answer, err := parser.AAAAResource()
			if err != nil {
				return nil, err
			}
			ips = append(ips, netip.AddrFrom16(answer.AAAA))
		default:
			if err := parser.SkipAnswer(); err != nil {
				return nil, err
			}
		}
	}
}
