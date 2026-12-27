package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/analytics"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/auth"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/config"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/dbrestore"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/decklist"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/httpapi"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/images"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/ingest"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/jobs"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/scryfall"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/store"
)

func main() {
	cfg := config.Load()

	rootCtx := context.Background()
	pool, err := pgxpool.New(rootCtx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(rootCtx); err != nil {
		log.Fatalf("db ping: %v", err)
	}

	if len(os.Args) > 1 && os.Args[1] == "restore" {
		os.Exit(runRestore(rootCtx, pool, os.Args[2:]))
	}

	st := store.New(pool)

	if err := st.Migrate(rootCtx); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	// Fills card-list positions migration 0010 left NULL; a no-op once they are set.
	// Not fatal: a position only picks a tile's fallback art, never worth refusing to boot.
	if r, err := st.BackfillCardPositions(rootCtx, decklist.ListEntries); err != nil {
		log.Printf("backfill card positions: %v", err)
	} else {
		log.Printf("backfill card positions: %d rows in %d decks, %d rows in %d cubes",
			r.DeckCards, r.Decks, r.CubeCards, r.Cubes)
	}

	if err := bootstrapAdmin(rootCtx, st, cfg); err != nil {
		log.Fatalf("bootstrap admin: %v", err)
	}

	scry := scryfall.New(cfg.ScryfallUserAgent, cfg.ScryfallMinInterval)
	imgCache := images.New(cfg.ImageCacheDir, cfg.ScryfallUserAgent)
	if err := imgCache.Probe(); err != nil {
		log.Fatalf("image cache dir %q is not writable: %v", imgCache.Dir(), err)
	}
	log.Printf("image cache dir: %s", imgCache.Dir())
	syncer := ingest.NewSyncer(st, scry, imgCache)
	resolver := decklist.NewResolver(st, scry)
	engine := analytics.NewEngine(st, cfg)

	// Before the worker starts: anything still 'running' is from a dead process.
	requeued, failed, err := st.RecoverJobs(rootCtx, jobs.MaxAttempts)
	if err != nil {
		log.Fatalf("recover jobs: %v", err)
	}
	if requeued > 0 || failed > 0 {
		log.Printf("jobs: recovered %d interrupted job(s), failed %d", requeued, failed)
	}

	workerCtx, cancelWorker := context.WithCancel(rootCtx)
	defer cancelWorker()
	worker := jobs.NewWorker(st, 2*time.Second)
	worker.Register("sync_cube", func(ctx context.Context, payload json.RawMessage) error {
		var p struct {
			CubeID string `json:"cube_id"`
		}
		if err := json.Unmarshal(payload, &p); err != nil {
			return err
		}
		id, err := uuid.Parse(p.CubeID)
		if err != nil {
			return err
		}
		return syncer.SyncCube(ctx, id)
	})
	worker.Register("recompute_analytics", func(ctx context.Context, payload json.RawMessage) error {
		var p struct {
			CubeID  string `json:"cube_id"`
			Trigger string `json:"trigger"`
		}
		if err := json.Unmarshal(payload, &p); err != nil {
			return err
		}
		id, err := uuid.Parse(p.CubeID)
		if err != nil {
			return err
		}
		trigger := p.Trigger
		if trigger == "" {
			trigger = "manual"
		}
		return engine.Recompute(ctx, id, trigger)
	})
	worker.Register(jobs.PruneJobType, jobs.NewPruner(st, cfg.Retention).Handle)
	go worker.Run(workerCtx)

	restorer := dbrestore.NewRunner(pool, cfg.DumpDir, worker.Pause, worker.Resume)

	scheduler := jobs.NewScheduler(st, cfg.SyncInterval)
	go scheduler.Run(workerCtx)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpapi.New(st, cfg, resolver, imgCache, restorer).Router(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		log.Printf("listening on %s", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	cancelWorker()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}

// runRestore is `server restore --file <dump>`: flash the database from a dump and
// print the reimport report. It skips the boot-time Migrate on purpose — the
// restore rebuilds the schema itself — and must never run as part of a deploy.
func runRestore(ctx context.Context, pool *pgxpool.Pool, args []string) int {
	fs := flag.NewFlagSet("restore", flag.ExitOnError)
	file := fs.String("file", "", "pg_dump -Fc file to restore, e.g. /dumps/<name>.dump")
	_ = fs.Parse(args)
	if *file == "" {
		fmt.Fprintln(os.Stderr, "usage: server restore --file /dumps/<name>.dump")
		return 2
	}
	report, err := store.RestoreDump(ctx, pool, *file)
	if err != nil {
		log.Printf("restore failed; the database is unchanged: %v", err)
		return 1
	}
	report.WriteText(os.Stdout)
	return 0
}

func bootstrapAdmin(ctx context.Context, st *store.Store, cfg config.Config) error {
	if cfg.BootstrapAdminUsername == "" || cfg.BootstrapAdminPassword == "" {
		return nil
	}
	n, err := st.CountUsers(ctx)
	if err != nil || n > 0 {
		return err
	}
	hash, err := auth.HashPassword(cfg.BootstrapAdminPassword)
	if err != nil {
		return err
	}
	u := &domain.User{
		Username:     cfg.BootstrapAdminUsername,
		DisplayName:  cfg.BootstrapAdminUsername,
		Role:         domain.RoleAdmin,
		PasswordHash: &hash,
	}
	if cfg.BootstrapAdminEmail != "" {
		u.Email = &cfg.BootstrapAdminEmail
	}
	if err := st.CreateUser(ctx, u); err != nil {
		return err
	}
	log.Printf("bootstrapped admin user %q", u.Username)
	return nil
}
