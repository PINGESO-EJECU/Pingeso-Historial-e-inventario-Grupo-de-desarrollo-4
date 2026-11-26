// Package api traduce HTTP <-> casos de uso. Define los structs del contrato (de los que
// Huma genera contracts/openapi.yaml) y los handlers. No contiene reglas de negocio ni SQL.
package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"historial-inventario/apps/api/internal/service"
)

const Titulo = "Historial e inventario"

// VersionContrato es la versión del contrato (SemVer), independiente de la versión del binario.
// Subir MINOR al agregar endpoints o campos opcionales; un cambio incompatible exige /api/v2.
const VersionContrato = "0.1.0"

// ValidadorToken valida el JWT de sesión y devuelve el usuario.
type ValidadorToken interface {
	Validar(token string) (service.Usuario, error)
}

type Opciones struct {
	Entorno      string // dev | test | prod
	FrontendURL  string
	CookieSesion string
	// Listo verifica dependencias para /readyz (PostgreSQL).
	Listo func(ctx context.Context) error
}

// Handlers implementa los endpoints sobre el servicio de negocio.
type Handlers struct {
	svc *service.Servicio
}

// Nueva arma el router con el contrato completo y los middlewares.
func Nueva(o Opciones, svc *service.Servicio, v ValidadorToken) (http.Handler, huma.API) {
	mux := http.NewServeMux()
	api := humago.New(mux, configHuma(o))
	api.UseMiddleware(autenticacion(api, v, o.CookieSesion))
	Registrar(api, &Handlers{svc: svc})

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if o.Listo != nil {
			if err := o.Listo(r.Context()); err != nil {
				http.Error(w, "base de datos no disponible", http.StatusServiceUnavailable)
				return
			}
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	return conRequestID(conLog(conCORS(o.FrontendURL, mux))), api
}

// Contrato devuelve la API sin dependencias, solo para exportar el OpenAPI.
func Contrato() huma.API {
	_, api := Nueva(Opciones{Entorno: "dev", CookieSesion: "sesion"}, nil, nil)
	return api
}

func configHuma(o Opciones) huma.Config {
	cfg := huma.DefaultConfig(Titulo, VersionContrato)
	cfg.Servers = []*huma.Server{{URL: "http://localhost:5141", Description: "Local (desarrollo)"}}
	cfg.Tags = []*huma.Tag{
		{Name: "Historial de ventas", Description: "Ventas del servicio de Ventas (Grupo 9) con filtros, resumen y detalle"},
		{Name: "Inventario", Description: "Inventario restante según el servicio de Stock (Grupo 8)"},
		{Name: "Cortes de inventario", Description: "Fotos del inventario guardadas por este servicio, para comparar en el tiempo"},
		{Name: "Reportes", Description: "Exportación CSV (separador ';', UTF-8 con BOM) guardada para descargar después"},
		{Name: "Filtros guardados", Description: "Combinaciones de filtros con nombre, propias de cada usuario"},
	}
	cfg.Info.Description = "Paquete de trabajo 'Historial e inventario' (Grupo 4): historial de " +
		"ventas con filtros, resumen, inventario restante, cortes de inventario, reportes CSV y " +
		"filtros guardados. Consume Ventas (Grupo 9) y Stock (Grupo 8)."
	cfg.OpenAPIPath = "/api/openapi"
	cfg.DocsPath = "/api/docs"
	cfg.SchemasPath = "/api/schemas"
	if o.Entorno == "prod" {
		cfg.OpenAPIPath, cfg.DocsPath, cfg.SchemasPath = "", "", ""
	}
	cfg.CreateHooks = nil // sin $schema ni Link en las respuestas
	cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		esquemaCookie: {
			Type: "apiKey", In: "cookie", Name: o.CookieSesion,
			Description: "JWT de sesión emitido por el servicio de identidad (cookie HttpOnly)",
		},
		esquemaBearer: {
			Type: "http", Scheme: "bearer", BearerFormat: "JWT",
			Description: "Mismo JWT, para llamadas entre servicios",
		},
	}
	return cfg
}
