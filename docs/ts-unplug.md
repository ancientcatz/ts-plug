# Forward a remote HTTP service

Use `ts-plug unplug` when a client needs a localhost URL for a service on
your tailnet. It listens on localhost and forwards plain HTTP to one host.

```sh
ts-plug unplug --dir ./state-api --port 3000 api.example.ts.net:8080
```

In another terminal, run `curl http://localhost:3000/health`. The remote
service receives a request for `/health` on port 8080.

The local and remote ports both default to 80. Use a local port above 1024
if your system restricts access to lower ports. For IPv6 with an explicit
port, use brackets, for example `[fd7a:115c:a1e0::1]:8080`.

The [node options](README.md#node-identity) apply here. The default hostname
is `tsunplug`. Existing `ts-unplug` invocations still work after `make install`.

## Run under systemd

For a persistent forwarder, give the service a private state directory.
This example assumes you installed the executable in `/usr/local/bin`.

```ini
[Unit]
Description=Local access to the staging API
After=network-online.target

[Service]
DynamicUser=yes
StateDirectory=tsplug-api
ExecStart=/usr/local/bin/ts-plug unplug --dir /var/lib/tsplug-api --port 8080 api.example.ts.net
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

Check the service journal for the login link on first use.

## Troubleshooting

If a request stalls, check that the remote port serves plain HTTP and that
your tailnet policy permits the connection. Add `--debug-tsnet` to see
connection logs. Compare small and large requests with a client timeout
so a stalled upload does not block your shell indefinitely.

For HTTPS or a client that supports SOCKS5, use [ts-plug proxy](ts-unplug-proxy.md).
A local HTTP forwarder cannot carry raw PostgreSQL or Redis connections.
