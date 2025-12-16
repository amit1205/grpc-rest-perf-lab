package main

import (
	"log"
	"net/http"
	"os"

	"github.com/you/grpc-rest-perf-lab/internal/orders"
	"github.com/you/grpc-rest-perf-lab/internal/obs"
	"github.com/you/grpc-rest-perf-lab/internal/restnative"
)

func main() {
	obs.Register()

	addr := env("HTTP_ADDR", ":8080")
	pprofAddr := env("PPROF_ADDR", ":6061")

	store := orders.NewStore()

	go func() {
		log.Printf("[pprof] listening on %s", pprofAddr)
		if err := http.ListenAndServe(pprofAddr, obs.PprofMux()); err != nil {
			log.Fatalf("pprof: %v", err)
		}
	}()

	srv := restnative.New(store)
	log.Printf("[http] listening on %s", addr)
	if err := http.ListenAndServe(addr, srv.Routes()); err != nil {
		log.Fatalf("http server error: %v", err)
	}
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" { return v }
	return d
}
