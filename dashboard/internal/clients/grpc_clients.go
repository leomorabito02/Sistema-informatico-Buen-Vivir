package clients

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc"

	"buenvivir/dashboard/api/proto/authpb"
	"buenvivir/dashboard/api/proto/educationpb"
	"buenvivir/dashboard/api/proto/humanpromotionpb"
	"buenvivir/dashboard/api/proto/laborpb"
	"buenvivir/dashboard/internal/transport"
)

// GRPCUpstreams holds secured gRPC clients for every upstream microservice aggregated by Dashboard.
type GRPCUpstreams struct {
	Auth           authpb.AuthServiceClient
	Education      educationpb.EducationServiceClient
	HumanPromotion humanpromotionpb.HumanPromotionServiceClient
	Labor          laborpb.LaborServiceClient
	conns          []*grpc.ClientConn
}

// NewGRPCUpstreams dials configured upstream gRPC targets using TLS 1.3/mTLS + OIDC + Service JWT.
func NewGRPCUpstreams(ctx context.Context, authTarget, eduTarget, laborTarget, hpTarget string) (*GRPCUpstreams, error) {
	u := &GRPCUpstreams{}

	dial := func(rawTarget, serviceName string) (*grpc.ClientConn, error) {
		rawTarget = strings.TrimSpace(rawTarget)
		if rawTarget == "" {
			return nil, nil
		}
		cfg := transport.GRPCClientConfigFromEnv(rawTarget, serviceName, "dashboard")
		conn, err := transport.NewGRPCClientConn(ctx, cfg)
		if err != nil {
			return nil, fmt.Errorf("failed connecting to %s gRPC (%s): %w", serviceName, rawTarget, err)
		}
		u.conns = append(u.conns, conn)
		return conn, nil
	}

	if conn, err := dial(authTarget, "auth"); err != nil {
		_ = u.Close()
		return nil, err
	} else if conn != nil {
		u.Auth = authpb.NewAuthServiceClient(conn)
	}

	if conn, err := dial(eduTarget, "education"); err != nil {
		_ = u.Close()
		return nil, err
	} else if conn != nil {
		u.Education = educationpb.NewEducationServiceClient(conn)
	}

	if conn, err := dial(laborTarget, "labor-integration"); err != nil {
		_ = u.Close()
		return nil, err
	} else if conn != nil {
		u.Labor = laborpb.NewLaborServiceClient(conn)
	}

	if conn, err := dial(hpTarget, "human-promotion"); err != nil {
		_ = u.Close()
		return nil, err
	} else if conn != nil {
		u.HumanPromotion = humanpromotionpb.NewHumanPromotionServiceClient(conn)
	}

	return u, nil
}

// Close closes all underlying gRPC client connections.
func (u *GRPCUpstreams) Close() error {
	if u == nil {
		return nil
	}
	var firstErr error
	for _, conn := range u.conns {
		if err := conn.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
