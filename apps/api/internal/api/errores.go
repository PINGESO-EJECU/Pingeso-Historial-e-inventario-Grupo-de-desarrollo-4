package api

import (
	"context"
	"log/slog"

	"github.com/danielgtaylor/huma/v2"

	"historial-inventario/apps/api/internal/contexto"
	"historial-inventario/apps/api/internal/service"
)

// errorHTTP traduce un error del service a RFC 9457. Nunca expone trazas, SQL ni rutas
// internas: el detalle técnico solo va al log.
func errorHTTP(ctx context.Context, err error) error {
	e, ok := service.ComoError(err)
	if !ok {
		slog.ErrorContext(ctx, "error interno", "request_id", contexto.RequestID(ctx), "error", err.Error())
		return huma.Error500InternalServerError("error interno")
	}
	switch e.Tipo {
	case service.TipoNoEncontrado:
		return huma.Error404NotFound(e.Mensaje)
	case service.TipoValidacion:
		return huma.Error422UnprocessableEntity(e.Mensaje, &huma.ErrorDetail{
			Message: e.Mensaje, Location: e.Campo,
		})
	case service.TipoConflicto:
		return huma.Error409Conflict(e.Mensaje)
	case service.TipoExternoTimeout:
		slog.WarnContext(ctx, "servicio externo sin respuesta", "request_id", contexto.RequestID(ctx), "error", err.Error())
		return huma.Error504GatewayTimeout(e.Mensaje)
	case service.TipoExternoNoDisponible:
		slog.WarnContext(ctx, "servicio externo con error", "request_id", contexto.RequestID(ctx), "error", err.Error())
		return huma.Error502BadGateway(e.Mensaje)
	default:
		slog.ErrorContext(ctx, "error interno", "request_id", contexto.RequestID(ctx), "error", err.Error())
		return huma.Error500InternalServerError("error interno")
	}
}
