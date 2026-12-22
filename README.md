# ts-plug

Share a local service on your Tailscale network, reach a remote HTTP service
on localhost, or run a SOCKS5 or HTTP proxy. All three use the same executable.

Build with Go 1.27.4 or later. Run `make` to put the executable and examples
in `build/`, or `make install` to install into `$(go env GOPATH)/bin`.

## Share a service

```sh
ts-plug --hostname myapp -- python -m http.server 8080 --bind 127.0.0.1
```

Follow the login link on first use. With HTTPS enabled for your tailnet,
open the URL that ts-plug prints. By default it forwards port 443 to
localhost:8080. Everything after `--` belongs to the child process.

## Reach one HTTP service

```sh
ts-plug unplug --dir ./state-api --port 8080 api.example.ts.net:8000
curl http://localhost:8080/health
```

## Reach multiple destinations

```sh
ts-plug proxy --dir ./state-proxy --socks5 localhost:1080 --http localhost:8080
curl --socks5-hostname localhost:1080 http://api.example.ts.net/
curl -x http://localhost:8080 http://api.example.ts.net/
```

Keep the listeners on loopback unless you control who can reach them.
The proxy has no client authentication.

## Short flags

Use `-d` for the state directory, `-n` for the hostname and `-D` for tsnet
debug logging in any mode. Run `ts-plug -V` for the version or add `-h`
to a command for help.

```sh
ts-plug -n web -S 443:3000 -l info -- node server.js
ts-plug unplug -d ./state-api -p8080 api.example.ts.net:8000
ts-plug proxy -vd ./state-proxy -s localhost:1080 -H localhost:8080
```

When sharing a service, `-H`, `-S` and `-N` set the HTTP, HTTPS and DNS
port mappings. In proxy mode, `-H` and `-s` set the HTTP and SOCKS5 listen
addresses. The last example combines `-v` and `-d`. Use `-vv` to include
tsnet logs.

## Existing installations

Use two dashes for long names. Replace `-hostname` with `--hostname` or
`-n`, and `-help` with `--help` or `-h`. The Makefile installs `ts-unplug` and
`ts-unplug-proxy` as symlinks to `ts-plug`. Scripts can switch to
`ts-plug unplug` and `ts-plug proxy` without changing the remaining arguments.
If your child command is named `proxy`, `unplug`, `help` or `version`, put
`--` before it.

Run `ts-plug help`, `ts-plug help unplug` or `ts-plug help proxy` for options.
The [guides](docs/) cover state, port mappings, DNS, Funnel and Docker.

## Development

`make test` runs the race detector, Go vet and Staticcheck. Install Staticcheck
with `go install honnef.co/go/tools/cmd/staticcheck@v0.8.2` and put its bin
directory on your PATH. Use `make linux` for amd64 and arm64, or `make darwin`
for Apple silicon.

[BSD-3-Clause license](LICENSE)
