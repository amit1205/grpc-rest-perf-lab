package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/you/grpc-rest-perf-lab/internal/grpcserver"
	"github.com/you/grpc-rest-perf-lab/internal/orders"
	"github.com/you/grpc-rest-perf-lab/internal/obs"
)

func main() {
	obs.Register()

	grpcAddr := env("GRPC_ADDR", ":50051")
	pprofAddr := env("PPROF_ADDR", ":6060")
	metricsAddr := env("METRICS_ADDR", ":9090")

	store := orders.NewStore()

	go func() {
		log.Printf("[pprof] listening on %s", pprofAddr)
		if err := http.ListenAndServe(pprofAddr, obs.PprofMux()); err != nil {
			log.Fatalf("pprof: %v", err)
		}
	}()

	go func() {
		mux := http.NewServeMux()
		mux.Handle("/metrics", obs.MetricsHandler())
		log.Printf("[metrics] listening on %s", metricsAddr)
		if err := http.ListenAndServe(metricsAddr, mux); err != nil {
			log.Fatalf("metrics: %v", err)
		}
	}()

	err := grpcserver.Run(grpcserver.Config{Addr: grpcAddr}, store,
		grpcserver.EnforceDeadline(3*time.Second),
		grpcserver.LoggingUnary(),
	)
	if err != nil {
		log.Fatalf("grpc server error: %v", err)
	}
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" { return v }
	return d
}
