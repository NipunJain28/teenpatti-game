# Teen Patti

A Teen Patti game made for fun and for playing with friends.

A real-time Teen Patti home game: rooms, a Bank with loans and settle-up, chat, voice notes and a live mic.
It is an installable PWA.

- `web/`: React (Preact compat) + Vite PWA. Builds to `server/static`.
- `server/`: Go (GoFr) + Postgres. Owns all game state. Each room runs in memory behind one lock, and a
  background writer batches database writes.
- Media (avatars, voice notes) lives in object storage (Cloudflare R2). The database holds only links.

## Run locally

```sh
docker compose up -d                          # Postgres on :5433
cp server/configs/.env.example server/configs/.env   # set JWT_SECRET
(cd web && npm ci && npm run build)           # or `npm run dev` on :5173
(cd server && go run .)                       # http://localhost:8000
```

When no `MEDIA_BUCKET` is set, media is written to `server/data/media` and served at `/media`.

Tests: `cd server && go test -race ./...` and `cd web && npx tsc --noEmit -p .`.

## Free deploy with no card (current)

| Piece | Where |
|---|---|
| Web app | Cloudflare Pages (see step 3 below) |
| Server | Render free web service, from `render.yaml` (Docker, Singapore) |
| Database | Neon free Postgres |
| Media | Backblaze B2 (S3-compatible, public bucket) |
| Live-mic relay | Metered Open Relay (fixed credentials) |
| Backups | `.github/workflows/backup.yml`: a nightly `pg_dump`, kept as a 14-day artifact |

How to set it up:

1. **Neon.** Create a project in Singapore. Copy the host, user, password and database name into Render
   (`DB_HOST`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`). Save the full connection string as the repo secret
   `DATABASE_URL` for backups.
2. **Backblaze B2.**
   - Create a private bucket and an application key for it. (Public buckets need a card on new accounts.)
   - Set these on Render:
     - `MEDIA_BUCKET`
     - `MEDIA_ENDPOINT=s3.<region>.backblazeb2.com`
     - `MEDIA_REGION=<region>`
     - `MEDIA_ACCESS_KEY` (the key ID) and `MEDIA_SECRET_KEY`
     - Leave `MEDIA_PUBLIC_URL` empty. The server answers `/media/...` with a redirect to a signed B2 link
       that lasts 7 days, so files still download straight from B2.
3. **Metered.** Set `TURN_URL` to the TURN URLs, comma-separated, plus `TURN_USERNAME` and `TURN_PASSWORD`.
4. **Render.** New → Blueprint → this repo, then fill in the values marked "sync: false".
   - Set `ALLOWED_ORIGINS` and `ACCESS_CONTROL_ALLOW_ORIGIN` to the Pages URL.
   - Check that `https://<service>.onrender.com/.well-known/health` returns UP.
5. **Pages.** Use the settings in step 3 below, with `VITE_API_URL=https://<service>.onrender.com`.

Limits to know about:

- **Sleep.** A free Render service sleeps after 15 idle minutes, and the next visit wakes it in about a minute.
  Don't keep it awake with a pinger: the server pings the database every 10 s, which would keep Neon running
  and use up its free compute hours.
- **Restarts.** Rooms survive sleep and restarts, because they reload from Postgres on the next join.
- **Upgrading.** The Oracle VM setup below is the path when you outgrow this. The app code stays the same.

## Production layout on a VM (upgrade path)

| Piece | Where | Notes |
|---|---|---|
| Web app | Cloudflare Pages | Global CDN. `web/public/_headers` sets caching and security headers |
| API + game socket | Oracle Cloud Always Free Ampere VM | Go binary under systemd, behind Caddy (HTTPS, gzip/zstd) |
| Database | Postgres on the same VM | Nightly `pg_dump` to R2 (`deploy/backup.sh`) |
| Media | Cloudflare R2 (public bucket on a custom domain or r2.dev) | Free egress. Files are immutable and cached for a year |
| Fallback | Fly.io (`server/Dockerfile`, `server/fly.toml`) | Needs a card on file. Pair with a managed Postgres |

Rooms live in memory on one server process. That handles thousands of concurrent tables on one VM. Running
more than one server process would need room-to-server routing, so the VM is scaled up rather than out.

### 1. R2

1. Create the buckets `teenpatti-media` and `teenpatti-backups`.
2. Give `teenpatti-media` a public URL: either connect a custom domain, e.g. `media.example.com`, or enable
   r2.dev.
3. Add a CORS rule on `teenpatti-media` that allows `GET` from the web app's origin, so voice notes play in
   the browser.
4. Create an R2 API token with read and write access to both buckets.
5. Add lifecycle rules: on `teenpatti-media`, delete objects under the `voice/` prefix after 30 days. On
   `teenpatti-backups`, nothing is needed, because the backup script already prunes old dumps.

### 2. Server VM

1. Create an Ampere A1 VM running Ubuntu 24.04, with a public IP.
2. Open ports 80 and 443 in both the VCN security list and the VM firewall:
   ```sh
   sudo iptables -I INPUT -p tcp -m multiport --dports 80,443 -j ACCEPT
   sudo netfilter-persistent save
   ```
3. Point a domain at the IP, e.g. `api.example.com`. A free DuckDNS name works.
4. Install the packages:
   ```sh
   sudo apt install -y postgresql caddy rclone
   ```
5. Create the database:
   ```sh
   sudo -u postgres createuser teenpatti -P
   sudo -u postgres createdb -O teenpatti teenpatti
   ```
6. Build the binary with `deploy/build.sh`. Then copy `deploy/out/teenpatti`, `deploy/backup.sh` and `server/configs/.env.example`
   to `/opt/teenpatti/`. Save the example as `/opt/teenpatti/configs/.env`.
7. Fill in `/opt/teenpatti/configs/.env`:
   - The DB settings and `JWT_SECRET`.
   - `TRUSTED_PROXY=true`.
   - `ALLOWED_ORIGINS=https://<your pages domain>` and `ACCESS_CONTROL_ALLOW_ORIGIN=https://<your pages domain>`.
   - `MEDIA_BUCKET=teenpatti-media`.
   - `MEDIA_ENDPOINT=<account id>.r2.cloudflarestorage.com`.
   - `MEDIA_ACCESS_KEY` and `MEDIA_SECRET_KEY`.
   - `MEDIA_PUBLIC_URL=https://media.example.com`.
8. Create the service user:
   ```sh
   sudo useradd -r -s /usr/sbin/nologin teenpatti
   sudo mkdir -p /opt/teenpatti/data
   sudo chown -R teenpatti /opt/teenpatti
   ```
9. Install and start the server:
   ```sh
   sudo cp deploy/teenpatti.service /etc/systemd/system/
   sudo systemctl enable --now teenpatti
   ```
10. Set up Caddy. Copy `deploy/Caddyfile` to `/etc/caddy/Caddyfile` and set `API_DOMAIN=api.example.com` in
    `/etc/default/caddy`. Then run `sudo systemctl restart caddy`.
11. Set up the live-mic relay. Without it, phones on mobile data often can't hear each other.
    - Run `sudo apt install -y coturn`.
    - Copy `deploy/turnserver.conf` to `/etc/turnserver.conf`. Fill in the domain, the public and private IPs,
      and a secret from `openssl rand -hex 32`.
    - Open UDP and TCP 3478, and UDP 49160–49660, in both the security list and the VM firewall.
    - In `.env`, set `TURN_SECRET` to the same secret, plus
      `TURN_URL=turn:<api domain>:3478?transport=udp,turn:<api domain>:3478?transport=tcp`.
    - Run `sudo systemctl enable --now coturn`, then restart the server.
    - Check with the Trickle ICE page (webrtc.github.io) using credentials from `/api/ice`. A `relay`
      candidate must appear.
12. Set up backups:
    - Configure an rclone remote `r2` with the R2 token.
    - Add a crontab entry: `30 3 * * * BACKUP_REMOTE=r2:teenpatti-backups /opt/teenpatti/backup.sh`.
    - Test a restore once: `gunzip -c dump.sql.gz | psql teenpatti`.

Migrations run automatically when the server starts.

### 3. Web app on Cloudflare Pages

- Root directory: `web`
- Build command: `npm ci && npm run build -- --outDir dist`
- Output directory: `dist`
- Environment variables:
  - `VITE_API_URL=https://api.example.com`
  - `VITE_SITE_URL=https://<project>.pages.dev` (the full link for the WhatsApp preview image)
  - `NODE_VERSION=22`

Leave `VITE_API_URL` unset when the Go server serves the web app itself (local dev, or the Fly fallback).

## Operations

- **Health:** `GET /.well-known/alive` (process up) and `GET /.well-known/health` (database reachable).
- **Metrics:** Prometheus format on `METRICS_PORT` (default 2121). Keep this port private.
- **Live mic:** a WebRTC mesh. When a direct connection fails it goes through coturn on the VM. Relay
  logins come from `/api/ice` (signed-in users only) and expire after a day. Dropped calls retry by
  themselves, including after a Wi-Fi/mobile data switch.
- **Logs:** JSON lines on stdout (`journalctl -u teenpatti`).
- **Rate limits:**
  - `/api/auth/*`: 20 requests a minute per IP.
  - Login: 10 attempts per 15 minutes per email.
- **Idle games:** a game with no one connected for 15 minutes ends by itself. Games left over from a restart
  are closed in the database every hour.
- **Deploying a new server binary:** run `TP_HOST=ubuntu@<ip> TP_KEY=<key> deploy/ship.sh`. It runs the tests, uploads, restarts and checks health, and rolls back by itself if the new build is unhealthy. Rooms are flushed to Postgres on
  shutdown and reload on the next join.
