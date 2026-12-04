package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

// Registrar declara todas las operaciones del contrato. Cada una declara su permiso.
func Registrar(api huma.API, h *Handlers) {
	// Historial de ventas
	registrar(api, huma.Operation{
		OperationID: "listar-historial-ventas", Method: http.MethodGet, Path: "/api/historial-ventas",
		Summary: "Historial de ventas filtrado y paginado", Tags: []string{"Historial de ventas"},
		Description: "Ordenado por fecha descendente. Las fechas se interpretan en hora de Chile.",
	}, PermisoHistorialConsultar, h.listarHistorial)
	registrar(api, huma.Operation{
		OperationID: "resumir-historial-ventas", Method: http.MethodGet, Path: "/api/historial-ventas/resumen",
		Summary: "Totales del historial filtrado, por día y por medio de pago", Tags: []string{"Historial de ventas"},
	}, PermisoHistorialConsultar, h.resumirHistorial)
	registrar(api, huma.Operation{
		OperationID: "obtener-venta-historial", Method: http.MethodGet, Path: "/api/historial-ventas/{id}",
		Summary: "Detalle de una venta del historial", Tags: []string{"Historial de ventas"},
	}, PermisoHistorialConsultar, h.obtenerVenta)

	// Inventario restante
	registrar(api, huma.Operation{
		OperationID: "listar-inventario", Method: http.MethodGet, Path: "/api/inventarios",
		Summary: "Inventario restante con filtros y resumen", Tags: []string{"Inventario"},
	}, PermisoInventarioConsultar, h.listarInventario)

	// Cortes de inventario
	registrar(api, huma.Operation{
		OperationID: "crear-corte-inventario", Method: http.MethodPost, Path: "/api/cortes-inventario",
		Summary: "Guarda una foto del inventario restante", Tags: []string{"Cortes de inventario"},
		Description: "Acepta Idempotency-Key: un reintento con la misma clave devuelve el mismo corte (200) " +
			"en vez de crear otro (201). La misma clave con otra solicitud responde 409.",
		DefaultStatus: http.StatusCreated,
	}, PermisoInventarioOperar, h.crearCorte)
	registrar(api, huma.Operation{
		OperationID: "listar-cortes-inventario", Method: http.MethodGet, Path: "/api/cortes-inventario",
		Summary: "Lista los cortes de inventario (sin items)", Tags: []string{"Cortes de inventario"},
	}, PermisoInventarioConsultar, h.listarCortes)
	registrar(api, huma.Operation{
		OperationID: "obtener-corte-inventario", Method: http.MethodGet, Path: "/api/cortes-inventario/{id}",
		Summary: "Obtiene un corte con sus items", Tags: []string{"Cortes de inventario"},
	}, PermisoInventarioConsultar, h.obtenerCorte)
	registrar(api, huma.Operation{
		OperationID: "diferencias-corte-inventario", Method: http.MethodGet, Path: "/api/cortes-inventario/{id}/diferencias",
		Summary: "Compara un corte con el inventario restante actual", Tags: []string{"Cortes de inventario"},
	}, PermisoInventarioConsultar, h.diferenciasCorte)

	// Reportes
	registrar(api, huma.Operation{
		OperationID: "generar-reporte", Method: http.MethodPost, Path: "/api/reportes",
		Summary: "Genera y guarda un reporte CSV", Tags: []string{"Reportes"},
		Description: "Requiere además historial:consultar (tipos de ventas) o inventario:consultar (inventario). " +
			"Acepta Idempotency-Key con la misma semántica que los cortes.",
		DefaultStatus: http.StatusCreated,
	}, PermisoReportesOperar, h.generarReporte)
	registrar(api, huma.Operation{
		OperationID: "listar-reportes", Method: http.MethodGet, Path: "/api/reportes",
		Summary: "Lista los reportes generados", Tags: []string{"Reportes"},
	}, PermisoReportesOperar, h.listarReportes)
	registrar(api, huma.Operation{
		OperationID: "obtener-reporte", Method: http.MethodGet, Path: "/api/reportes/{id}",
		Summary: "Metadatos de un reporte", Tags: []string{"Reportes"},
	}, PermisoReportesOperar, h.obtenerReporte)
	registrar(api, huma.Operation{
		OperationID: "descargar-reporte", Method: http.MethodGet, Path: "/api/reportes/{id}/archivo",
		Summary: "Descarga el archivo CSV (separador ';', UTF-8 con BOM)", Tags: []string{"Reportes"},
		Responses: map[string]*huma.Response{
			"200": {
				Description: "Archivo CSV",
				Content: map[string]*huma.MediaType{
					"text/csv": {Schema: &huma.Schema{Type: "string", Format: "binary"}},
				},
			},
		},
	}, PermisoReportesOperar, h.descargarReporte)

	// Filtros guardados
	registrar(api, huma.Operation{
		OperationID: "crear-filtro-guardado", Method: http.MethodPost, Path: "/api/filtros-guardados",
		Summary: "Guarda un filtro con nombre para el usuario actual", Tags: []string{"Filtros guardados"},
		Description:   "Un filtro de ventas requiere historial:consultar; uno de inventario, inventario:consultar.",
		DefaultStatus: http.StatusCreated,
	}, PermisoSesion, h.crearFiltro)
	registrar(api, huma.Operation{
		OperationID: "listar-filtros-guardados", Method: http.MethodGet, Path: "/api/filtros-guardados",
		Summary: "Lista los filtros del usuario actual", Tags: []string{"Filtros guardados"},
	}, PermisoSesion, h.listarFiltros)
	registrar(api, huma.Operation{
		OperationID: "actualizar-filtro-guardado", Method: http.MethodPatch, Path: "/api/filtros-guardados/{id}",
		Summary: "Cambia el nombre o los filtros de un filtro del usuario actual", Tags: []string{"Filtros guardados"},
		Description: "Solo se modifican los campos enviados; el tipo no cambia. Enviar ventas requiere " +
			"historial:consultar; inventario, inventario:consultar. Un filtro de otro usuario responde 404.",
	}, PermisoSesion, h.actualizarFiltro)
	registrar(api, huma.Operation{
		OperationID: "eliminar-filtro-guardado", Method: http.MethodDelete, Path: "/api/filtros-guardados/{id}",
		Summary: "Elimina un filtro del usuario actual", Tags: []string{"Filtros guardados"},
		DefaultStatus: http.StatusNoContent,
	}, PermisoSesion, h.eliminarFiltro)
}

// registrar agrega permiso, seguridad y errores comunes a la operación.
func registrar[I, O any](api huma.API, op huma.Operation, permiso string, h func(context.Context, *I) (*O, error)) {
	op.Metadata = map[string]any{metaPermiso: permiso}
	op.Security = []map[string][]string{{esquemaCookie: {}}, {esquemaBearer: {}}}
	op.Errors = append(op.Errors, http.StatusUnauthorized, http.StatusForbidden, http.StatusUnprocessableEntity,
		http.StatusInternalServerError)
	if strings.Contains(op.Path, "{id}") {
		op.Errors = append(op.Errors, http.StatusNotFound)
	}
	if op.Method == http.MethodPost || op.Method == http.MethodPatch {
		op.Errors = append(op.Errors, http.StatusConflict)
	}
	// Operaciones que dependen de Ventas o Stock: 502 si fallan, 504 si no responden a tiempo.
	if strings.HasPrefix(op.Path, "/api/historial-ventas") || strings.HasPrefix(op.Path, "/api/inventarios") ||
		strings.HasSuffix(op.Path, "/diferencias") ||
		(op.Method == http.MethodPost && op.Path != "/api/filtros-guardados") {
		op.Errors = append(op.Errors, http.StatusBadGateway, http.StatusGatewayTimeout)
	}
	if permiso != PermisoSesion {
		op.Description = "Permiso: `" + permiso + "`. " + op.Description
	} else {
		op.Description = "Requiere sesión. " + op.Description
	}
	huma.Register(api, op, h)
}
