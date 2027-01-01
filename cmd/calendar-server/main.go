package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	calendar "github.com/localitas/localitas-app-calendar"
	"github.com/localitas/localitas-go"
	"github.com/urfave/cli/v3"
)

var (
	version = "dev"
	commit  = "unknown"
	logger  = slog.Default().With("component", "calendar")
)

func main() {
	app := &cli.Command{
		Name:    "calendar-server",
		Usage:   "Calendar app server",
		Version: version + " (" + commit + ")",
		Commands: []*cli.Command{
			serveCommand(),
			migrateCommand(),
		},
		DefaultCommand: "serve",
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return serveAction(ctx, cmd)
		},
	}

	if err := app.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}

func commonFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{Name: "listen", Value: "127.0.0.1:0", Usage: "listen address (core reaches the app over loopback; a container passes :8000)"},
		&cli.StringFlag{Name: "base-path", Value: "/", Usage: "URL prefix for <base href>"},
	}
}

// newClient is the app's client of core: CORE_URL and LOCALITAS_API_TOKEN
// from its environment, which core sets for every app it starts and
// localitas run for a native run.
func newClient() (*client.Client, error) {
	return client.Default()
}

func serveCommand() *cli.Command {
	return &cli.Command{
		Name:   "serve",
		Usage:  "Start the Calendar server",
		Flags:  commonFlags(),
		Action: serveAction,
	}
}

func serveAction(ctx context.Context, cmd *cli.Command) error {
	basePath := cmd.String("base-path")
	c, err := newClient()
	if err != nil {
		return err
	}
	coreURL, token := c.BaseURL(), c.Token()

	// Account passwords, OAuth client secrets and tokens are stored encrypted;
	// refuse to start without a key rather than failing on the first write.
	if err := client.RequireSecretKey(); err != nil {
		return fmt.Errorf("encryption key: %w", err)
	}

	a := calendar.New(c, basePath)

	dbID, err := a.Install(ctx)
	if err != nil {
		return fmt.Errorf("install: %w", err)
	}
	logger.Info("database ready", "db_id", dbID)

	if err := a.InitStore(coreURL, dbID, token); err != nil {
		return fmt.Errorf("init store: %w", err)
	}
	defer a.Store.Close()

	mux := http.NewServeMux()
	a.RegisterRoutes(mux)
	mux.HandleFunc("GET /health.json", calendar.HandleHealth)
	mux.HandleFunc("GET /cron.json", calendar.HandleCron)

	ln, err := net.Listen("tcp", cmd.String("listen"))
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	addr := ln.Addr().(*net.TCPAddr)
	fmt.Printf("calendar-server listening on http://localhost:%d\n", addr.Port)

	announcement := c.Announce(ln)

	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		logger.Info("shutting down")
		if err := announcement.Withdraw(); err != nil {
			logger.Error("withdraw from core failed", "error", err)
		}
		os.Exit(0)
	}()

	return http.Serve(ln, mux)
}

func migrateCommand() *cli.Command {
	return &cli.Command{
		Name:  "migrate",
		Usage: "Run database migrations without starting the server",
		Flags: commonFlags(),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			c, err := newClient()
			if err != nil {
				return err
			}
			a := calendar.New(c, "/")
			dbID, err := a.Install(ctx)
			if err != nil {
				return fmt.Errorf("migrate: %w", err)
			}
			logger.Info("migrations complete", "db_id", dbID)
			return nil
		},
	}
}
