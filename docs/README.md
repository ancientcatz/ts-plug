# ts-plug guides

- [Share a service](ts-plug.md) over HTTP, HTTPS, Funnel or DNS.
- [Forward one HTTP service](ts-unplug.md) to a local port.
- [Run a SOCKS5 or HTTP proxy](ts-unplug-proxy.md) for clients that choose their own destinations.
- [Try a development workflow](use-cases.md) or [build a container](docker.md).

## Node identity

Each running command starts its own Tailscale node. Give concurrent processes
separate state directories and hostnames. Keep these directories private.
They contain the credentials that let a node reconnect without another login.

All modes accept `--hostname`, `--dir` and `--debug-tsnet`. Sharing a service
defaults to `.data`. The other modes require an explicit directory.

Pass `--advertise-tags tag:web,tag:dev` to request tags allowed by your
tailnet policy. Use `--logout-on-exit` when you want the node to log out on
shutdown. Leave it off to reuse the login on the next run.
