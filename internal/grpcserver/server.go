package grpcserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"strings"
	"time"

	"github.com/you/grpc-rest-perf-lab/internal/orders"
	"github.com/you/grpc-rest-perf-lab/internal/obs"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

type Server struct {
	store *orders.Store
}

func New(store *orders.Store) *Server { return &Server{store: store} }

// ---- ServiceDesc + handlers (no codegen required) ----

const FullServiceName = "orders.v1.OrdersService"

var serviceDesc = grpc.ServiceDesc{
	ServiceName: FullServiceName,
	HandlerType: (*Server)(nil),
	Methods: []grpc.MethodDesc{
		{MethodName: "CreateOrder", Handler: createOrderHandler},
		{MethodName: "GetOrder", Handler: getOrderHandler},
	},
	Streams: []grpc.StreamDesc{
		{StreamName: "ListOrders", Handler: listOrdersHandler, ServerStreams: true},
		{StreamName: "BatchCreateOrders", Handler: batchCreateOrdersHandler, ClientStreams: true},
	},
	Metadata: "proto/orders/v1/orders.proto",
}

func Register(grpcServer *grpc.Server, s *Server) {
	grpcServer.RegisterService(&serviceDesc, s)
}

func createOrderHandler(srv any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
	in := new(structpb.Struct)
	if err := dec(in); err != nil { return nil, err }
	if interceptor == nil {
		return srv.(*Server).CreateOrder(ctx, in)
	}
	info := &grpc.UnaryServerInfo{Server: srv, FullMethod: "/" + FullServiceName + "/CreateOrder"}
	h := func(ctx context.Context, req any) (any, error) { return srv.(*Server).CreateOrder(ctx, req.(*structpb.Struct)) }
	return interceptor(ctx, in, info, h)
}

func getOrderHandler(srv any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
	in := new(structpb.Struct)
	if err := dec(in); err != nil { return nil, err }
	if interceptor == nil {
		return srv.(*Server).GetOrder(ctx, in)
	}
	info := &grpc.UnaryServerInfo{Server: srv, FullMethod: "/" + FullServiceName + "/GetOrder"}
	h := func(ctx context.Context, req any) (any, error) { return srv.(*Server).GetOrder(ctx, req.(*structpb.Struct)) }
	return interceptor(ctx, in, info, h)
}

type listOrdersStream interface {
	grpc.ServerStream
	Send(*structpb.Struct) error
}

func listOrdersHandler(srv any, stream grpc.ServerStream) error {
	in := new(structpb.Struct)
	if err := stream.RecvMsg(in); err != nil { return err }
	return srv.(*Server).ListOrders(in, &listOrdersStreamWrapper{ServerStream: stream})
}

type listOrdersStreamWrapper struct{ grpc.ServerStream }
func (w *listOrdersStreamWrapper) Send(m *structpb.Struct) error { return w.ServerStream.SendMsg(m) }

type batchCreateOrdersStream interface {
	grpc.ServerStream
	Recv() (*structpb.Struct, error)
	SendAndClose(*structpb.Struct) error
}

func batchCreateOrdersHandler(srv any, stream grpc.ServerStream) error {
	return srv.(*Server).BatchCreateOrders(&batchCreateOrdersStreamWrapper{ServerStream: stream})
}

type batchCreateOrdersStreamWrapper struct{ grpc.ServerStream }
func (w *batchCreateOrdersStreamWrapper) Recv() (*structpb.Struct, error) {
	m := new(structpb.Struct)
	if err := w.ServerStream.RecvMsg(m); err != nil { return nil, err }
	return m, nil
}
func (w *batchCreateOrdersStreamWrapper) SendAndClose(m *structpb.Struct) error { return w.ServerStream.SendMsg(m) }

// ---- Business methods ----

func (s *Server) CreateOrder(ctx context.Context, req *structpb.Struct) (*structpb.Struct, error) {
	obs.InFlight.WithLabelValues("grpc").Inc()
	defer obs.InFlight.WithLabelValues("grpc").Dec()

	// Basic auth example using metadata
	md, _ := metadata.FromIncomingContext(ctx)
	auth := strings.Join(md.Get("authorization"), ",")
	if auth == "" {
		// keep it soft (demo): log, don't reject
		log.Printf("[grpc] missing authorization header")
	}

	o, err := orders.StructToOrder(req)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if o.ID == "" || o.UserID == "" {
		return nil, status.Error(codes.InvalidArgument, "id and user_id required")
	}
	if o.CreatedUnix == 0 {
		o.CreatedUnix = time.Now().Unix()
	}
	s.store.Put(o)
	return orders.OrderToStruct(o)
}

func (s *Server) GetOrder(ctx context.Context, req *structpb.Struct) (*structpb.Struct, error) {
	obs.InFlight.WithLabelValues("grpc").Inc()
	defer obs.InFlight.WithLabelValues("grpc").Dec()

	f := req.GetFields()
	idV := f["id"]
	if idV == nil || idV.GetStringValue() == "" {
		return nil, status.Error(codes.InvalidArgument, "id required")
	}
	o, err := s.store.Get(idV.GetStringValue())
	if err != nil {
		if errors.Is(err, orders.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "not found")
		}
		return nil, status.Error(codes.Internal, "store error")
	}
	return orders.OrderToStruct(o)
}

func (s *Server) ListOrders(req *structpb.Struct, stream listOrdersStream) error {
	obs.InFlight.WithLabelValues("grpc").Inc()
	defer obs.InFlight.WithLabelValues("grpc").Dec()

	ctx := stream.Context()
	f := req.GetFields()
	user := ""
	if f["user_id"] != nil { user = f["user_id"].GetStringValue() }
	limit := 0
	if f["limit"] != nil { limit = int(f["limit"].GetNumberValue()) }
	if user == "" { return status.Error(codes.InvalidArgument, "user_id required") }

	ordersList, err := s.store.ListByUser(user, limit)
	if err != nil { return status.Error(codes.Internal, "store error") }

	for _, o := range ordersList {
		select {
		case <-ctx.Done():
			return status.Error(codes.DeadlineExceeded, "client cancelled/deadline")
		default:
		}
		st, err := orders.OrderToStruct(o)
		if err != nil { return status.Error(codes.Internal, "encode error") }
		if err := stream.Send(st); err != nil { return err }
	}
	return nil
}

func (s *Server) BatchCreateOrders(stream batchCreateOrdersStream) error {
	obs.InFlight.WithLabelValues("grpc").Inc()
	defer obs.InFlight.WithLabelValues("grpc").Dec()

	created := int32(0)
	for {
		msg, err := stream.Recv()
		if err != nil {
			if errors.Is(err, io.EOF) {
				out, _ := structpb.NewStruct(map[string]any{"created": float64(created)})
				return stream.SendAndClose(out)
			}
			return err
		}
		o, err := orders.StructToOrder(msg)
		if err != nil { return status.Error(codes.InvalidArgument, err.Error()) }
		if o.ID == "" || o.UserID == "" { return status.Error(codes.InvalidArgument, "id and user_id required") }
		if o.CreatedUnix == 0 { o.CreatedUnix = time.Now().Unix() }
		s.store.Put(o)
		created++
	}
}

// ---- Bootstrap ----

type Config struct {
	Addr string
}

func Run(cfg Config, store *orders.Store, unaryInts ...grpc.UnaryServerInterceptor) error {
	lis, err := net.Listen("tcp", cfg.Addr)
	if err != nil { return fmt.Errorf("listen: %w", err) }

	chain := grpc.ChainUnaryInterceptor(unaryInts...)
	gs := grpc.NewServer(chain)

	Register(gs, New(store))
	reflection.Register(gs)

	log.Printf("[grpc] listening on %s", cfg.Addr)
	return gs.Serve(lis)
}
