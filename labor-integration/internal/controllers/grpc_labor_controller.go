package controllers

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"buenvivir/labor-integration/api/proto/laborpb"
	"buenvivir/labor-integration/internal/repositories"
)

// GrpcLaborController serves internal gRPC queries for LaborService.
type GrpcLaborController struct {
	laborpb.UnimplementedLaborServiceServer
	applications repositories.ApplicationSummaryLister
}

// NewGrpcLaborController constructs the gRPC handler for LaborService.
func NewGrpcLaborController(applications repositories.ApplicationSummaryLister) *GrpcLaborController {
	return &GrpcLaborController{applications: applications}
}

func (c *GrpcLaborController) ListApplicationsSummary(ctx context.Context, _ *laborpb.ListApplicationsSummaryRequest) (*laborpb.ListApplicationsSummaryResponse, error) {
	if c.applications == nil {
		return nil, status.Error(codes.Unavailable, "applications lister not configured")
	}
	apps, err := c.applications.ListAll(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	out := make([]*laborpb.ApplicationSummaryItem, 0, len(apps))
	for _, a := range apps {
		item := &laborpb.ApplicationSummaryItem{
			Id:            a.ID,
			ParticipantId: a.ParticipantID,
			Status:        a.Status,
		}
		if !a.ApplicationDate.IsZero() {
			item.ApplicationDate = a.ApplicationDate.UTC().Format(time.RFC3339)
		}
		if !a.UpdatedAt.IsZero() {
			item.UpdatedAt = a.UpdatedAt.UTC().Format(time.RFC3339)
		}
		out = append(out, item)
	}
	return &laborpb.ListApplicationsSummaryResponse{Applications: out}, nil
}
