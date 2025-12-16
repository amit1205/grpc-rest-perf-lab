SHELL := /bin/bash

.PHONY: tidy build run-grpc run-rest run-proxy perf-grpc perf-rest

tidy:
	go mod tidy

build:
	mkdir -p bin
	go build -o bin/orders-grpc ./cmd/orders-grpc
	go build -o bin/orders-rest-native ./cmd/orders-rest-native
	go build -o bin/orders-rest-proxy ./cmd/orders-rest-proxy

run-grpc:
	go run ./cmd/orders-grpc

run-rest:
	go run ./cmd/orders-rest-native

run-proxy:
	GRPC_TARGET=127.0.0.1:50051 go run ./cmd/orders-rest-proxy

perf-grpc:
	ghz --config perf/ghz/create_unary.json 127.0.0.1:50051

perf-rest:
	cat perf/vegeta/create_order.txt | sed "s/{{ID}}/1/g" | vegeta attack -duration=20s -rate=500 | vegeta report
