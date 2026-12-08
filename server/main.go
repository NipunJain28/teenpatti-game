package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"gofr.dev/pkg/gofr"
	"gofr.dev/pkg/gofr/container"
	gows "gofr.dev/pkg/gofr/websocket"

	"teenpatti/internal/auth"
	"teenpatti/internal/handler"
	"teenpatti/internal/limit"
	"teenpatti/internal/media"
	"teenpatti/internal/room"
	"teenpatti/internal/store"
	"teenpatti/migrations"
)

func main() {
	// Hosts like Render pick the port and pass it as PORT.
	if p := os.Getenv("PORT"); p != "" && os.Getenv("HTTP_PORT") == "" {
		_ = os.Setenv("HTTP_PORT", p)
	}

	app := gofr.New()
	app.Migrate(migrations.All())

	secret := app.Config.Get("JWT_SECRET")
	if len(secret) < 32 {
		app.Logger().Fatal("JWT_SECRET must be at least 32 characters")
	}

	a := auth.New(secret, app.Config.Get("GOOGLE_CLIENT_ID"))
	sqlDB := &sqlRef{}
	app.OnStart(func(ctx *gofr.Context) error {
		if ctx.SQL == nil {
			return errors.New("set DB_* in configs/.env — a Postgres database is required")
		}

		sqlDB.DB = ctx.SQL

		return nil
	})

	db := store.New(sqlDB)
	rooms := room.NewManager(db, app.Logger())
	files, err := media.New(media.Config{
		Endpoint:  app.Config.Get("MEDIA_ENDPOINT"),
		Region:    app.Config.GetOrDefault("MEDIA_REGION", "auto"),
		Bucket:    app.Config.Get("MEDIA_BUCKET"),
		AccessKey: app.Config.Get("MEDIA_ACCESS_KEY"),
		SecretKey: app.Config.Get("MEDIA_SECRET_KEY"),
		PublicURL: app.Config.Get("MEDIA_PUBLIC_URL"),
		Dir:       app.Config.GetOrDefault("MEDIA_DIR", "./data/media"),
	})
	if err != nil {
		app.Logger().Fatalf("media storage: %v", err)
	}

	h := handler.New(rooms, db, a, files)

	allowed := strings.Split(app.Config.Get("ALLOWED_ORIGINS"), ",")
	app.OverrideWebsocketUpgrader(gows.NewWSUpgrader(gows.WithCheckOrigin(func(r *http.Request) bool {
		return originAllowed(r, allowed)
	})).Upgrader)
	behindProxy := app.Config.Get("TRUSTED_PROXY") == "true"
	app.UseMiddleware(limit.Middleware("/api/auth/", limit.New(20, time.Minute), app.Config.Get("CLIENT_IP_HEADER"), behindProxy), cacheHeaders, a.Middleware())

	switch f := files.(type) {
	case *media.Disk:
		app.UseMiddleware(f.Serve("/media/"))
	case *media.S3:
		if f.Private() {
			app.UseMiddleware(f.Serve("/media/"))
		}
	}

	app.WebSocket("/ws", h.WS)
	app.GET("/api/config", h.Config)
	app.POST("/api/auth/signup", h.Signup)
	app.POST("/api/auth/login", h.Login)
	app.POST("/api/auth/google", h.Google)
	app.GET("/api/me", h.Me)
	app.PUT("/api/me", h.UpdateMe)
	app.POST("/api/me/avatar", h.UploadAvatar)
	app.GET("/api/me/profile", h.Profile)
	app.GET("/api/me/games", h.Games)
	app.GET("/api/ice", handler.ICE(app.Config.Get("TURN_URL"), app.Config.Get("TURN_USERNAME"), app.Config.Get("TURN_PASSWORD"), app.Config.Get("TURN_SECRET")))

	if _, err := os.Stat("./static"); err == nil {
		app.AddStaticFiles("/", "./static")
	}

	sweepCtx, stopSweep := context.WithCancel(context.Background())
	go rooms.Sweep(sweepCtx) // first tick is a minute in, after OnStart has the DB

	app.Run()
	stopSweep()
	rooms.Close()
}

// originAllowed accepts same-host requests and any origin listed in ALLOWED_ORIGINS.
func originAllowed(r *http.Request, allowed []string) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}

	u, err := url.Parse(origin)
	if err != nil {
		return false
	}

	if u.Host == r.Host {
		return true
	}

	for _, a := range allowed {
		if a = strings.TrimSpace(a); a != "" && (a == "*" || a == origin) {
			return true
		}
	}

	return false
}

// cacheHeaders lets browsers keep hashed builds and media forever, and always recheck the app shell.
func cacheHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path

		switch {
		case strings.HasPrefix(p, "/assets/"), strings.HasPrefix(p, "/media/"):
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		case !strings.HasPrefix(p, "/api/") && p != "/ws" && !strings.HasPrefix(p, "/.well-known/"):
			w.Header().Set("Cache-Control", "no-cache")
		}

		next.ServeHTTP(w, r)
	})
}

// sqlRef hands GoFr's SQL datasource to the store once the app has started.
type sqlRef struct{ container.DB }
