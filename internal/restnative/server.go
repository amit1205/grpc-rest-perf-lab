package restnative

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/you/grpc-rest-perf-lab/internal/orders"
	"github.com/you/grpc-rest-perf-lab/internal/obs"
)

type Server struct {
	store *orders.Store
}

func New(store *orders.Store) *Server { return &Server{store: store} }

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/orders", s.handleOrders)
	mux.HandleFunc("/v1/orders/", s.handleOrderByID)
	mux.HandleFunc("/v1/users/", s.handleUsers)
	mux.Handle("/metrics", obs.MetricsHandler())
	return withMiddleware(mux)
}

func withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		obs.InFlight.WithLabelValues("http").Inc()
		defer obs.InFlight.WithLabelValues("http").Dec()

		start := time.Now()
		rw := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(rw, r)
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

func (s *Server) handleOrders(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		var o orders.Order
		if err := json.NewDecoder(r.Body).Decode(&o); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		if o.ID == "" || o.UserID == "" {
			http.Error(w, "id and user_id required", http.StatusBadRequest)
			return
		}
		if o.CreatedUnix == 0 {
			o.CreatedUnix = time.Now().Unix()
		}
		s.store.Put(o)
		writeJSON(w, o)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleOrderByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/v1/orders/")
	if id == "" {
		http.Error(w, "id required", http.StatusBadRequest)
		return
	}
	o, err := s.store.Get(id)
	if err != nil {
		if err == orders.ErrNotFound {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		http.Error(w, "store error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, o)
}

func (s *Server) handleUsers(w http.ResponseWriter, r *http.Request) {
	// GET /v1/users/{user_id}/orders?limit=...
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/v1/users/")
	parts := strings.Split(path, "/")
	if len(parts) < 2 || parts[1] != "orders" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	userID := parts[0]
	limit := 0
	if l := r.URL.Query().Get("limit"); l != "" {
		if v, err := strconv.Atoi(l); err == nil {
			limit = v
		}
	}
	list, err := s.store.ListByUser(userID, limit)
	if err != nil {
		http.Error(w, "store error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, list)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("content-type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		log.Printf("[http] encode error: %v", err)
	}
}
