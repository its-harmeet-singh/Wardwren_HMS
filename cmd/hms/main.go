// Command hms runs the hospital management system.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"hms/internal/api"
	"hms/internal/auth"
	"hms/internal/live"
	"hms/internal/simulator"
	"hms/internal/store"
	"hms/web"
)

const demoFile = "hms-demo.db"

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on")
	file := flag.String("db", "hms.db", "database file (ignored with --demo)")
	demo := flag.Bool("demo", false, "start a simulated hospital with made-up patients; its data is reset on every start")
	secure := flag.Bool("secure-cookies", false, "set when served over HTTPS")
	flag.Parse()
	if err := run(*addr, *file, *demo, *secure); err != nil {
		fmt.Fprintln(os.Stderr, "hms:", err)
		os.Exit(1)
	}
}

func run(addr, file string, demo, secure bool) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if demo {
		file = demoFile
		for _, suffix := range []string{"", "-wal", "-shm"} {
			if err := os.Remove(demoFile + suffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("reset demo data (is it already running?): %w", err)
			}
		}
	}
	hub := live.NewHub()
	var clock simulator.Clock // real time, except while the demo hospital is being filled
	st, err := store.Open(file, clock.Now, hub.Publish)
	if err != nil {
		return err
	}
	defer st.Close()

	cfg := api.Config{Store: st, Hub: hub, Web: web.Files(), SecureCookies: secure, Now: time.Now}
	background := []func(context.Context){func(ctx context.Context) { keepTime(ctx, st) }}
	if demo {
		sim, err := simulator.New(ctx, st, clock.SetBehind)
		if err != nil {
			return fmt.Errorf("create demo hospital: %w", err)
		}
		cfg.Demo = simulator.Logins
		background = append(background, sim.Run)
	} else if err := firstRun(ctx, st); err != nil {
		return err
	}

	srv := &http.Server{Addr: addr, Handler: api.New(cfg), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 2 * time.Minute}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	finished := make(chan struct{}, len(background))
	for _, fn := range background {
		go func() { fn(ctx); finished <- struct{}{} }()
	}
	fmt.Printf("Hospital Management System: http://%s\nPress Ctrl+C to stop.\n", addr)

	select {
	case err = <-failed:
		stop()
	case <-ctx.Done():
		hub.Close() // ends live connections so that shutdown does not wait for them
		wait, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err = srv.Shutdown(wait)
	}
	for range background {
		<-finished
	}
	return err
}

func keepTime(ctx context.Context, st *store.Store) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if err := st.Tick(ctx); err != nil && ctx.Err() == nil {
				slog.Error("timed work failed", "err", err)
			}
		}
	}
}

// firstRun creates an administrator with a one-time password.
func firstRun(ctx context.Context, st *store.Store) error {
	if exists, err := st.HasStaff(ctx); err != nil || exists {
		return err
	}
	password := auth.RandomPassword()
	if _, err := st.CreateStaff(ctx, store.System, store.NewStaff{Username: "admin", Name: "Administrator", Role: auth.Admin, Password: password, MustChange: true}); err != nil {
		return err
	}
	fmt.Printf("First run. Sign in as \"admin\" with this one-time password: %s\n", password)
	return nil
}
