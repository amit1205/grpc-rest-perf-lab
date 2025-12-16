# grpc-rest-perf-lab

A self-contained repo to learn and compare **gRPC vs REST** in Go, with built-in hooks for **perf testing** and **profiling**.

This project intentionally avoids `protoc`/codegen so you can clone + run without extra dependencies.
To do that, the gRPC service uses **`google.protobuf.Struct`** payloads and manually-registered gRPC handlers.

You still get real gRPC concepts:
- unary + streaming RPCs
- HTTP/2 transport
- deadlines / cancellation
- metadata (e.g., `authorization`)
- interceptors (logging + deadline enforcement)
- reflection (for `grpcurl`)
- Prometheus metrics
- pprof CPU/mem profiling

## Services

| Component | Purpose | Default addr |
|---|---|---|
| `orders-grpc` | gRPC server | `:50051` |
| `orders-rest-native` | Pure REST server | `:8080` |
| `orders-rest-proxy` | REST -> gRPC proxy (gateway-like) | `:8081` |

pprof:
- gRPC: `:6060`
- REST native: `:6061`
- REST proxy: `:6062`

metrics:
- gRPC: `:9090/metrics`
- REST native/proxy: `:8080/metrics`, `:8081/metrics`

## Quickstart

### 1) Run gRPC server

```bash
make run-grpc
```

### 2) Run REST-native server (separate terminal)

```bash
make run-rest
```

### 3) (Optional) Run REST->gRPC proxy (separate terminal)

```bash
make run-proxy
```

## Try it

### REST-native

Create:
```bash
curl -sS -XPOST http://127.0.0.1:8080/v1/orders \
  -H 'content-type: application/json' \
  -d '{"id":"1","user_id":"u1","items":[{"sku":"sku-1","qty":1}]}' | jq
```

Get:
```bash
curl -sS http://127.0.0.1:8080/v1/orders/1 | jq
```

List:
```bash
curl -sS "http://127.0.0.1:8080/v1/users/u1/orders?limit=10" | jq
```

### gRPC via grpcurl (reflection enabled)

Install grpcurl:
```bash
go install github.com/fullstorydev/grpcurl/cmd/grpcurl@latest
```

Create:
```bash
grpcurl -plaintext -d '{
  "fields": {
    "id": {"stringValue":"1"},
    "user_id": {"stringValue":"u1"},
    "items": {"listValue":{"values":[
      {"structValue":{"fields":{"sku":{"stringValue":"sku-1"},"qty":{"numberValue":1}}}}
    ]}}
  }
}' 127.0.0.1:50051 orders.v1.OrdersService/CreateOrder
```

Get:
```bash
grpcurl -plaintext -d '{"fields":{"id":{"stringValue":"1"}}}' \
  127.0.0.1:50051 orders.v1.OrdersService/GetOrder
```

## Perf tests

### Tools
- **gRPC:** `ghz`
- **REST:** `vegeta`

```bash
go install github.com/bojand/ghz/cmd/ghz@latest
go install github.com/tsenart/vegeta/v12@latest
```

### Run
```bash
make perf-rest
make perf-grpc
```

Or run the combined script:
```bash
./perf/scripts/run_all.sh
```

## Profiling (pprof)

Capture CPU profiles while load is running:

```bash
curl -o grpc_cpu.pprof http://127.0.0.1:6060/debug/pprof/profile?seconds=30
curl -o rest_cpu.pprof http://127.0.0.1:6061/debug/pprof/profile?seconds=30

go tool pprof -http=:0 grpc_cpu.pprof
go tool pprof -http=:0 rest_cpu.pprof
```

## Notes on “apples-to-apples”

You can compare:
1. **gRPC direct** (`orders-grpc`)
2. **REST native** (`orders-rest-native`)
3. **REST proxy → gRPC** (`orders-rest-proxy`) to measure translation overhead

