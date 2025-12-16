package restproxy

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/you/grpc-rest-perf-lab/internal/obs"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/structpb"
)

type Server struct {
	cc *grpc.ClientConn
}

func New(cc *grpc.ClientConn) *Server { return &Server{cc: cc} }

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/orders", s.handleOrders)
	mux.HandleFunc("/v1/orders/", s.handleOrderByID)
	mux.HandleFunc("/v1/users/", s.handleUsers)
	mux.Handle("/metrics", obs.MetricsHandler())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		obs.InFlight.WithLabelValues("http_proxy").Inc()
		defer obs.InFlight.WithLabelValues("http_proxy").Dec()

		start := time.Now()
		rw := &statusWriter{ResponseWriter: w, status: 200}
		mux.ServeHTTP(rw, r)
		obs.ObserveHTTP(start, r.URL.Path, r.Method, strconv.Itoa(rw.status))
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

const fullService = "/orders.v1.OrdersService"

func (s *Server) handleOrders(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		var m map[string]any
		if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		st, err := structpb.NewStruct(m)
		if err != nil { http.Error(w, "bad body", http.StatusBadRequest); return }

		ctx := outgoingCtx(r)
		out := new(structpb.Struct)
		if err := s.cc.Invoke(ctx, fullService+"/CreateOrder", st, out); err != nil {
			grpcToHTTP(w, err); return
		}
		writeStruct(w, out)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleOrderByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet { w.WriteHeader(http.StatusMethodNotAllowed); return }
	id := strings.TrimPrefix(r.URL.Path, "/v1/orders/")
	if id == "" { http.Error(w, "id required", http.StatusBadRequest); return }

	st, _ := structpb.NewStruct(map[string]any{"id": id})
	ctx := outgoingCtx(r)
	out := new(structpb.Struct)
	if err := s.cc.Invoke(ctx, fullService+"/GetOrder", st, out); err != nil { grpcToHTTP(w, err); return }
	writeStruct(w, out)
}

func (s *Server) handleUsers(w http.ResponseWriter, r *http.Request) {
	// GET /v1/users/{user_id}/orders?limit=...
	if r.Method != http.MethodGet { w.WriteHeader(http.StatusMethodNotAllowed); return }
	path := strings.TrimPrefix(r.URL.Path, "/v1/users/")
	parts := strings.Split(path, "/")
	if len(parts) < 2 || parts[1] != "orders" { w.WriteHeader(http.StatusNotFound); return }
	userID := parts[0]
	limit := 0
	if l := r.URL.Query().Get("limit"); l != "" {
		if v, err := strconv.Atoi(l); err == nil { limit = v }
	}
	st, _ := structpb.NewStruct(map[string]any{"user_id": userID, "limit": float64(limit)})

	// Server-streaming call via low-level client stream
	ctx := outgoingCtx(r)
	desc := &grpc.StreamDesc{ServerStreams: true}
	stream, err := s.cc.NewStream(ctx, desc, fullService+"/ListOrders")
	if err != nil { grpcToHTTP(w, err); return }
	if err := stream.SendMsg(st); err != nil { grpcToHTTP(w, err); return }
	if err := stream.CloseSend(); err != nil { grpcToHTTP(w, err); return }

	orders := make([]map[string]any, 0, 32)
	for {
		msg := new(structpb.Struct)
		err := stream.RecvMsg(msg)
		if err != nil {
			if strings.Contains(err.Error(), "EOF") { break }
			grpcToHTTP(w, err); return
		}
		orders = append(orders, msg.AsMap())
	}
	writeJSON(w, orders)
}

func outgoingCtx(r *http.Request) context.Context {
	// Propagate auth header -> gRPC metadata, and add a default deadline for fairness
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	_ = cancel // cancel triggered by request lifecycle anyway, but keeping explicit isn't needed here

	md := metadata.New(nil)
	if v := r.Header.Get("authorization"); v != "" {
		md.Set("authorization", v)
	}
	return metadata.NewOutgoingContext(ctx, md)
}

func writeStruct(w http.ResponseWriter, st *structpb.Struct) {
	writeJSON(w, st.AsMap())
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("content-type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		log.Printf("[http-proxy] encode error: %v", err)
	}
}

func grpcToHTTP(w http.ResponseWriter, err error) {
	// Keep it simple: map common status codes based on error string/code
	msg := err.Error()
	if strings.Contains(msg, "NotFound") {
		http.Error(w, "not found", http.StatusNotFound); return
	}
	if strings.Contains(msg, "InvalidArgument") {
		http.Error(w, "bad request", http.StatusBadRequest); return
	}
	if strings.Contains(msg, "DeadlineExceeded") {
		http.Error(w, "timeout", http.StatusGatewayTimeout); return
	}
	http.Error(w, "upstream error", http.StatusBadGateway)
}
