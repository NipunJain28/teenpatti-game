# Fallback image (Fly.io or any container host): web app and server in one container.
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
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /teenpatti .

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=server /teenpatti /app/teenpatti
COPY --from=web /src/server/static /app/static
COPY server/configs/.env.example /app/configs/.env
EXPOSE 8000
ENTRYPOINT ["/app/teenpatti"]
