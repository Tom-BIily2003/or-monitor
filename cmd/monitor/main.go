package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"or-monitor/internal/aggregate"
	"or-monitor/internal/api"
	"or-monitor/internal/config"
	"or-monitor/internal/ingest"
	"or-monitor/internal/logentry"
	"or-monitor/internal/storage"
	"or-monitor/internal/syslogframe"
)

func main() {
	dataDir := os.Getenv("OR_MONITOR_DATA")
	if dataDir == "" {
		dataDir = "/data"
	}
	cfg, err := config.Load(dataDir)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	loc, err := cfg.Location()
	if err != nil {
		log.Fatalf("timezone: %v", err)
	}

	store, err := storage.Open(dataDir + "/stats.db")
	if err != nil {
		log.Fatalf("storage: %v", err)
	}
	defer store.Close()

	agg := aggregate.NewAggregator(loc, cfg.SlowMs, store)

	srv, err := ingest.New(cfg.Listen.Syslog, cfg.SourceAllow,
		cfg.Ingest.QueueMaxBytes, cfg.Ingest.QueueMaxCount)
	if err != nil {
		log.Fatalf("ingest: %v", err)
	}

	ctx, cancel := signalContext()
	defer cancel()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); srv.Run(ctx) }()
	wg.Add(1)
	go func() { defer wg.Done(); agg.Run(ctx) }()

	// pipeline workers
	for i := 0; i < cfg.Ingest.Workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case p := <-srv.Out():
					n := len(p.Data)
					if payload, ok := syslogframe.Strip(p.Data, "or_access"); ok {
						if e, ok := logentry.Parse(payload); ok {
							agg.Add(e)
						}
					}
					srv.Release(n)
				}
			}
		}()
	}

	httpSrv := api.New(store, srv)
	go func() {
		log.Printf("HTTP listening on %s", cfg.Listen.HTTP)
		if err := httpSrv.ListenAndServe(cfg.Listen.HTTP); err != nil {
			log.Printf("http: %v", err)
		}
	}()

	log.Printf("or-monitor started, syslog %s", cfg.Listen.Syslog)
	<-ctx.Done()
	httpSrv.Shutdown()
	wg.Wait()
}

func signalContext() (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	go func() { <-ch; cancel() }()
	return ctx, cancel
}
