# ts-plug proxy Guide

**ts-plug proxy** runs local SOCKS5 and/or HTTP proxies that dial requested destinations through a `tsnet.Server`.

## Overview

ts-plug proxy allows you to:
- Use one local proxy process for many tailnet services
- Let proxy-aware tools choose the remote hostname and port
- Resolve tailnet hostnames through Tailscale status/DNS instead of local DNS
- Avoid running one fixed local port mapping per remote service

This differs from `ts-plug unplug`, which maps one local HTTP port to one fixed remote target.

## Installation

Build from source:
```sh
make ts-plug
```

Install to `$GOPATH/bin`:
```sh
make install
```

## Basic Usage

```sh
ts-plug proxy --dir <state-dir> (--socks5 <listen:port> | --http <listen:port>) [options]
```

Start a SOCKS5 proxy:
```sh
ts-plug proxy --dir ./state --socks5 localhost:1080
curl --socks5-hostname localhost:1080 http://myserver.tailnet.ts.net
```

For SOCKS5, use `socks5h://` or `--socks5-hostname` so the client sends the hostname to the proxy. Tailnet names are resolved from Tailscale status/DNS; public names fall back to normal tsnet egress.

Start an HTTP proxy:
```sh
ts-plug proxy --dir ./state --http localhost:8080
curl -x http://localhost:8080 http://myserver.tailnet.ts.net
```

Start both on different ports:
```sh
ts-plug proxy --dir ./state --socks5 localhost:1080 --http localhost:8080
```

Start both on the same port:
```sh
ts-plug proxy --dir ./state --socks5 localhost:1080 --http localhost:1080
```

## Configuration Flags

### Required

- `--dir` - Directory for tsnet server state
  - Stores Tailscale authentication and connection state
  - Example: `--dir ./state`, `--dir /var/lib/tsunplug-proxy`

- At least one listener flag:
  - `--socks5 <listen:port>` - Enable a SOCKS5 proxy listener
  - `--http <listen:port>` - Enable an HTTP proxy listener

### Optional

See [node options](README.md#node-identity) for tags and logout. The default
hostname is `tsunplug-proxy`. Use `--disable-exit-node` to skip automatic
exit node selection.

- `-v` - Log proxy connections and proxy dials
  ```sh
  ts-plug proxy --dir ./state -v --socks5 localhost:1080
  ```

- `-vv` - Log proxy connections, proxy dials, and `tsnet.Server` debug info
  ```sh
  ts-plug proxy --dir ./state -vv --socks5 localhost:1080
  ```

## Examples

### SOCKS5 With curl

Use SOCKS5 hostname mode so the tailnet DNS name is sent to the proxy:
```sh
ts-plug proxy --dir ./state --socks5 localhost:1080
curl --socks5-hostname localhost:1080 http://api-staging.tailnet.ts.net
```

For proxy URLs, use `socks5h://` rather than `socks5://` when the client supports it:
```sh
ALL_PROXY=socks5h://localhost:1080 curl http://api-staging.tailnet.ts.net
```

### HTTP Proxy With curl

```sh
ts-plug proxy --dir ./state --http localhost:8080
curl -x http://localhost:8080 http://api-staging.tailnet.ts.net
```

HTTPS through the HTTP proxy uses CONNECT:
```sh
curl -x http://localhost:8080 https://api-staging.tailnet.ts.net
```

### Browser Proxy

Start one or both proxy listeners:
```sh
ts-plug proxy --dir ./state --socks5 localhost:1080 --http localhost:8080
```

Configure your browser to use either SOCKS host `localhost:1080` or HTTP proxy `localhost:8080`.

The proxy does not use the local OS resolver for tailnet hostnames received from SOCKS5 or HTTP proxy clients. Public names may use the normal resolver path inside `tsnet.Server.Dial`, which is necessary for general internet egress.

## Security Considerations

### Local Binding

Use a loopback listen address such as `localhost:1080` or `127.0.0.1:1080` unless you intentionally want other machines to use the proxy.

### Authentication

This command does not implement proxy authentication. Do not bind it to a shared interface unless the network path is already trusted and access-controlled.

### State Directory

The `--dir` contains sensitive Tailscale credentials. Protect it appropriately:
```sh
chmod 700 ./state
```

## Troubleshooting

### Missing Listener Error

At least one proxy listener is required:
```sh
ts-plug proxy --dir ./state --socks5 localhost:1080
ts-plug proxy --dir ./state --http localhost:8080
```

### Tailnet DNS Does Not Resolve With SOCKS5

Use SOCKS5 hostname mode:
```sh
curl --socks5-hostname localhost:1080 http://myserver.tailnet.ts.net
```

For proxy URLs, use `socks5h://` rather than `socks5://` when the client supports it:
```sh
ALL_PROXY=socks5h://127.0.0.1:1080 curl http://myserver.tailnet.ts.net
```

### Port Already in Use

```sh
lsof -i :1080
ts-plug proxy --dir ./state --socks5 localhost:1081
```

### Can't Reach Remote Service

1. Verify the remote hostname and port are correct
2. Check the remote service is running
3. Ensure your Tailscale identity has access to the destination
4. Try `tailscale ping myserver.tailnet.ts.net`

## See Also

- [ts-plug unplug Guide](./ts-unplug.md) - Fixed local port mapping to a tailnet service
- [ts-plug Guide](./ts-plug.md) - Expose local services to your tailnet
- [Main README](../README.md) - Quick start guide
