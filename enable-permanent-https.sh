#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

docker compose up -d

echo "Waiting for HTTPS to become ready..."
for _ in $(seq 1 30); do
  if curl -fsS --max-time 5 https://spaceboxprojets.duckdns.org/api/health >/dev/null; then
    systemctl --user disable --now gym-checkin-localtunnel.service 2>/dev/null || true
    echo "Permanent HTTPS is ready:"
    echo "https://spaceboxprojets.duckdns.org"
    exit 0
  fi
  sleep 4
done

echo "Docker is up, but HTTPS did not verify yet. Check Caddy logs:"
echo "docker compose logs caddy"
exit 1
