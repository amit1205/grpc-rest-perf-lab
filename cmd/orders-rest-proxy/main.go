package main

import (
	"log"
	"net/http"
	"os"

	"github.com/you/grpc-rest-perf-lab/internal/obs"
	"github.com/you/grpc-rest-perf-lab/internal/restproxy"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	obs.Register()

	httpAddr := env("HTTP_ADDR", ":8081")
	grpcTarget := env("GRPC_TARGET", "127.0.0.1:50051")
	pprofAddr := env("PPROF_ADDR", ":6062")

	cc, err := grpc.Dial(grpcTarget, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil { log.Fatalf("dial grpc: %v", err) }
	defer cc.Close()

	go func() {
		log.Printf("[pprof] listening on %s", pprofAddr)
		if err := http.ListenAndServe(pprofAddr, obs.PprofMux()); err != nil {
			log.Fatalf("pprof: %v", err)
		}
	}()

	srv := restproxy.New(cc)
	log.Printf("[http-proxy] listening on %s -> %s", httpAddr, grpcTarget)
	if err := http.ListenAndServe(httpAddr, srv.Routes()); err != nil {
		log.Fatalf("http proxy error: %v", err)
	}
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" { return v }
	return d
}
