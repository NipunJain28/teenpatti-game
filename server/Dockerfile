# Server image for Render, Fly.io or any container host; also serves the web app from /static.
FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.27-alpine AS server
WORKDIR /src/server
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
RUN CGO_ENABLED=0 go build -p 1 -trimpath -ldflags="-s -w" -o /teenpatti .  # -p 1: fits small build machines
# Settings come from the host's environment; ship a near-empty config file, not dev defaults.
RUN mkdir -p /out/configs /out/data && echo "APP_NAME=teen-patti" > /out/configs/.env

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=server /teenpatti /app/teenpatti
COPY --from=web /src/server/static /app/static
COPY --from=server --chown=nonroot /out/ /app/
EXPOSE 8000
ENTRYPOINT ["/app/teenpatti"]
