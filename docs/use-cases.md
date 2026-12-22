# Use Cases and Patterns

Examples for sharing a local service and reaching remote HTTP endpoints.

## Table of Contents

- [Development Workflows](#development-workflows)
- [Testing Scenarios](#testing-scenarios)
- [Deployment Patterns](#deployment-patterns)
- [Team Collaboration](#team-collaboration)
- [Hybrid Cloud Architectures](#hybrid-cloud-architectures)

## Development Workflows

### Microservices Development

**Scenario:** You're working on one microservice that depends on several others.

**Solution:** Forward the two HTTP APIs to local ports, then share your service:

```sh
# Expose remote auth service locally
ts-plug unplug --dir ./state-auth --port 8001 auth-service.tailnet.ts.net &

# Expose remote payment service locally
ts-plug unplug --dir ./state-payment --port 8002 payment-service.tailnet.ts.net &

# Run your service with local env vars
export AUTH_URL=http://localhost:8001
export PAYMENT_URL=http://localhost:8002
go run main.go &

# Share your development service
ts-plug --hostname orders-dev -- go run main.go
```

### Mobile App Development

**Scenario:** Testing a mobile app that needs to hit your local backend.

**Solution:** Use ts-plug to expose your backend with a stable URL:

```sh
# Start backend with ts-plug
ts-plug --hostname mobile-api-dev -- npm run dev

# Configure mobile app to use:
# https://mobile-api-dev.tailnet.ts.net

# Mobile device must be on your Tailnet (install Tailscale app)
```

**Benefits:**
- No need to update URLs constantly
- Works from physical devices
- Proper HTTPS for realistic testing

## Testing Scenarios

### Webhook Testing

**Scenario:** Testing GitHub/Stripe/Twilio webhooks locally.

**Solution:** Use ts-plug with `--public` flag:

```sh
# Start your webhook handler
ts-plug --public --hostname webhook-test -- python webhook_server.py

# Copy the public URL and paste into webhook settings
# https://webhook-test.tailnet.ts.net

# Webhooks will hit your local server
```

**Benefits:**
- No third-party tunneling services
- Automatic TLS certificates
- Tailscale identity in headers

### End-to-End Testing Against Staging

**Scenario:** Running E2E tests against a staging API.

**Solution:** Point your tests at a local URL for the staging API:

```sh
# Make staging API available at localhost
ts-plug unplug --dir ./state --port 8080 api-staging.tailnet.ts.net

# Run tests pointing to localhost
API_URL=http://localhost:8080 npm run test:e2e
```

**Benefits:**
- No need to change test configuration
- Faster than VPN
- Can run in CI with Tailscale

### Load Testing Remote Services

**Scenario:** Load test a service on your Tailnet.

**Solution:** Forward requests from the load generator to the remote HTTP service:

```sh
# Proxy remote service
ts-plug unplug --dir ./state --port 8080 service-under-test.tailnet.ts.net

# Run load tests against localhost
ab -n 10000 -c 100 http://localhost:8080/api/endpoint
```

## Deployment Patterns

### Sidecar-Free Container Deployment

**Scenario:** Deploy containerized apps without Tailscale sidecar complexity.

**Solution:** Use ts-plug as the container entrypoint:

```dockerfile
FROM node:18
WORKDIR /app
COPY package*.json ./
RUN npm install
COPY . .

# Add ts-plug binary
COPY --from=ghcr.io/yourorg/ts-plug:latest /ts-plug /usr/local/bin/

# Use ts-plug as entrypoint
ENTRYPOINT ["ts-plug", "--hostname", "myapp", "--dir", "/var/lib/tsplug", "--"]
CMD ["npm", "start"]
```

**Docker Compose:**
```yaml
version: '3'
services:
  app:
    build: .
    environment:
      - TS_AUTHKEY=${TS_AUTHKEY}
    volumes:
      - tsplug-state:/var/lib/tsplug

volumes:
  tsplug-state:
```

**Benefits:**
- No separate sidecar container
- Simpler orchestration
- Automatic HTTPS

### Homelab Services

**Scenario:** Expose homelab services securely.

**Solution:** Use ts-plug for each service:

```sh
# Pi-hole
ts-plug --dns --http --hostname pihole -- pihole-FTL

# Jellyfin media server
ts-plug --hostname jellyfin --https-port 443:8096 -- jellyfin

# Home Assistant
ts-plug --hostname homeassistant --https-port 443:8123 -- hass
```

**Benefits:**
- No port forwarding
- Automatic HTTPS
- No dynamic DNS needed

### Temporary Demo Environments

**Scenario:** Share a demo with a client without deployment.

**Solution:** Use ts-plug with `--public`:

```sh
# Start demo environment
ts-plug --public --hostname demo-acme-corp -- npm start

# Share URL with client (no Tailscale required)
# https://demo-acme-corp.tailnet.ts.net
```

## Team Collaboration

### Code Review Testing

**Scenario:** Reviewer wants to test a branch without checking it out.

**Solution:** Developer shares their branch with ts-plug:

```sh
# Developer runs their branch
ts-plug --hostname feature-xyz-alice -- npm run dev

# Reviewer accesses in browser
# https://feature-xyz-alice.tailnet.ts.net

# No git checkout needed!
```

### Designer Preview Environments

**Scenario:** Designers need to preview work-in-progress features.

**Solution:** Each developer exposes their environment:

```sh
# Frontend developer
ts-plug --hostname frontend-bob --http-port 80:3000 --https-port 443:3000 -- npm run dev

# Backend developer uses ts-plug unplug to access Bob's frontend
ts-plug unplug --dir ./state --port 3000 frontend-bob.tailnet.ts.net:80

# Backend developer exposes API
ts-plug --hostname api-carol -- go run main.go
```

### Pair Programming Across Locations

**Scenario:** Remote pair programming with live server access.

**Solution:** Host shares their development environment:

```sh
# Host runs server
ts-plug --hostname pairing-session -- bundle exec rails server

# Participant accesses same server
# Both see changes in real-time
```

## Hybrid Cloud Architectures

### Multi-Cloud Service Access

**Scenario:** Services spread across AWS, GCP, on-prem.

**Solution:** Use Tailscale subnet routers and ts-plug unplug:

```sh
# Access AWS service
ts-plug unplug --dir ./state-aws --port 8001 aws-api.tailnet.ts.net &

# Access GCP service
ts-plug unplug --dir ./state-gcp --port 8002 gcp-api.tailnet.ts.net &

# Access on-prem service
ts-plug unplug --dir ./state-onprem --port 8003 onprem-api.tailnet.ts.net &

# Your app sees everything as localhost
export AWS_API=http://localhost:8001
export GCP_API=http://localhost:8002
export ONPREM_API=http://localhost:8003
./run-app.sh
```

### Edge Computing

**Scenario:** Deploy to edge locations (Raspberry Pi, IoT devices).

**Solution:** Run ts-plug on edge devices:

```sh
# On Raspberry Pi
ts-plug --hostname sensor-living-room -- python sensor.py

# On another Pi
ts-plug --hostname sensor-garage -- python sensor.py

# Access all sensors from central dashboard
# No complex networking, no public IPs
```

## Advanced Patterns

### Service Mesh Alternative

Run each service with its own Tailscale identity:

```sh
# Each service exposes itself with ts-plug
ts-plug --hostname service-a -- ./service-a
ts-plug --hostname service-b -- ./service-b
ts-plug --hostname service-c -- ./service-c

# Services discover each other via Tailscale DNS
curl https://service-b.tailnet.ts.net/api
```

**Benefits:**
- Built-in encryption
- Automatic service discovery
- Identity-based access
- No complex mesh configuration

### Gradual Migration

**Scenario:** Migrating from monolith to microservices.

**Old monolith:**
```sh
ts-plug --hostname legacy-monolith --http -- ./monolith
```

**New microservices consume monolith:**
```sh
# New service uses ts-plug unplug to access old monolith
ts-plug unplug --dir ./state --port 8080 legacy-monolith.tailnet.ts.net

# New service exposes itself
ts-plug --hostname new-service -- ./new-service
```

**Frontend can use both during migration:**
```javascript
// Old endpoints
fetch('https://legacy-monolith.tailnet.ts.net/api/users')

// New endpoints
fetch('https://new-service.tailnet.ts.net/api/users')
```

## Security Patterns

### Zero Trust Access

Leverage Tailscale's built-in identity:

```go
// In your service
func handler(w http.ResponseWriter, r *http.Request) {
    user := r.Header.Get("Tailscale-User-Login")
    if user == "" {
        http.Error(w, "Unauthorized", 401)
        return
    }

    // User is authenticated by Tailscale
    // Implement authorization based on user
    if !isAuthorized(user) {
        http.Error(w, "Forbidden", 403)
        return
    }

    // Handle request
}
```

### Temporary Access

Share access temporarily without changing firewall rules:

```sh
# Start service with ts-plug
ts-plug --public --hostname temp-demo -- python -m http.server 8080

# Share URL with external user
# When done, stop ts-plug
# Access automatically revoked
```

## See Also

- [ts-plug Guide](./ts-plug.md)
- [ts-plug unplug Guide](./ts-unplug.md)
- [Docker Examples](./docker.md)
- [Main README](../README.md)
