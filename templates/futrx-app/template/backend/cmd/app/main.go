// The app's server. "app" starts it, "app backup" copies the database while it runs, "app restore" puts a copy back.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"app/internal/core/config"
	"app/internal/core/database"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{ReplaceAttr: withoutTime})))
	if err := run(os.Args[1:]); err != nil {
		slog.Error("stopped", "error", err)
		os.Exit(1)
	}
}

// The system's log already adds the time.
func withoutTime(groups []string, attr slog.Attr) slog.Attr {
	if attr.Key == slog.TimeKey && len(groups) == 0 {
		return slog.Attr{}
	}
	return attr
}

func run(args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	config, err := config.Load()
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return serve(ctx, config)
	}
	if command, ok := commands[args[0]]; ok {
		return command(ctx, config, args[1:])
	}
	return fmt.Errorf("unknown command %q", args[0])
}

// Short-lived second copies of this program. They keep work that needs much memory out of the server.
var commands = map[string]func(ctx context.Context, config config.Config, args []string) error{
	"backup":  backup,
	"restore": restore,
}

func backup(ctx context.Context, config config.Config, _ []string) error {
	db, err := database.Open(config.Data("db", "app.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	name, err := database.Backup(ctx, db, config.Data("backups"), database.Manual)
	if err != nil {
		return err
	}
	fmt.Println(config.Data("backups", name))
	return nil
}

func restore(ctx context.Context, config config.Config, args []string) error {
	if len(args) != 1 {
		return errors.New("say which copy to put back")
	}
	return database.Restore(ctx, config.Data("db", "app.db"), config.Data("backups"), args[0])
}

func serve(ctx context.Context, config config.Config) error {
	app, err := start(ctx, config)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", app.server.Addr)
	if err != nil {
		return errors.Join(err, app.db.Close())
	}
	failed := make(chan error, 1)
	go func() { failed <- app.server.Serve(listener) }()
	app.startClock(ctx, config)
	slog.Info("started", "name", config.Name, "port", config.Port)
	select {
	case err = <-failed:
	case <-ctx.Done():
	}
	closing, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := errors.Join(ignoreClosed(err), app.stop(closing)); err != nil {
		return err
	}
	slog.Info("stopped")
	return nil
}

func ignoreClosed(err error) error {
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
