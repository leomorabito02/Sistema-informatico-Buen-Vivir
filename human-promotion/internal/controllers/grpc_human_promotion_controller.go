package controllers

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"buenvivir/human-promotion/api/proto/humanpromotionpb"
	"buenvivir/human-promotion/internal/repositories"
)

// GrpcHumanPromotionController exposes read-only human promotion indicators over gRPC.
type GrpcHumanPromotionController struct {
	humanpromotionpb.UnimplementedHumanPromotionServiceServer
	repo repositories.IndicadoresRepository
}

// NewGrpcHumanPromotionController constructs the gRPC server handler for HumanPromotionService.
func NewGrpcHumanPromotionController(repo repositories.IndicadoresRepository) *GrpcHumanPromotionController {
	return &GrpcHumanPromotionController{repo: repo}
}

func (c *GrpcHumanPromotionController) GetIndicators(ctx context.Context, _ *humanpromotionpb.GetIndicatorsRequest) (*humanpromotionpb.GetIndicatorsResponse, error) {
	if c.repo == nil {
		return nil, status.Error(codes.Unavailable, "indicators repository not configured")
	}
	ind, err := c.repo.Indicadores(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	fichas := make([]*humanpromotionpb.FichaIndicatorItem, 0, len(ind.Fichas))
	for _, f := range ind.Fichas {
		item := &humanpromotionpb.FichaIndicatorItem{
			Id:             f.ID,
			ParticipanteId: f.ParticipanteID,
			Estado:         f.Estado,
			CreadaEn:       f.CreadaEn.UTC().Format(time.RFC3339),
		}
		if f.FechaBaja != nil && !f.FechaBaja.IsZero() {
			item.FechaBaja = f.FechaBaja.UTC().Format(time.RFC3339)
		}
		fichas = append(fichas, item)
	}

	hitos := make([]*humanpromotionpb.HitoIndicatorItem, 0, len(ind.Hitos))
	for _, h := range ind.Hitos {
		hitos = append(hitos, &humanpromotionpb.HitoIndicatorItem{
			ParticipanteId: h.ParticipanteID,
			Fecha:          h.Fecha,
		})
	}
	return &humanpromotionpb.GetIndicatorsResponse{Fichas: fichas, Hitos: hitos}, nil
}
