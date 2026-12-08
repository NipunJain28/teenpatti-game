#!/usr/bin/env bash
# Ships a new server build to the VM and checks it came back healthy.
# Usage: TP_HOST=ubuntu@<vm ip> TP_KEY=~/.ssh/<oracle key> deploy/ship.sh
set -euo pipefail
cd "$(dirname "$0")/.."

: "${TP_HOST:?set TP_HOST, e.g. ubuntu@1.2.3.4}"
: "${TP_KEY:?set TP_KEY to the SSH key file of the VM}"
ssh_=(ssh -i "$TP_KEY" -o StrictHostKeyChecking=accept-new "$TP_HOST")

(cd server && go test ./...)
deploy/build.sh
scp -i "$TP_KEY" deploy/out/teenpatti "$TP_HOST:/tmp/teenpatti.new"

# Keep the previous binary so a bad release can be rolled back with one move.
"${ssh_[@]}" 'set -e
  sudo install -o teenpatti -m 755 /tmp/teenpatti.new /opt/teenpatti/teenpatti.new
  sudo cp -p /opt/teenpatti/teenpatti /opt/teenpatti/teenpatti.prev 2>/dev/null || true
  sudo mv /opt/teenpatti/teenpatti.new /opt/teenpatti/teenpatti
  sudo systemctl restart teenpatti
  for i in $(seq 1 30); do
    if curl -fs localhost:8000/.well-known/health >/dev/null; then echo "healthy"; exit 0; fi
    sleep 1
  done
  echo "not healthy, rolling back"; sudo mv /opt/teenpatti/teenpatti.prev /opt/teenpatti/teenpatti
  sudo systemctl restart teenpatti; exit 1'
