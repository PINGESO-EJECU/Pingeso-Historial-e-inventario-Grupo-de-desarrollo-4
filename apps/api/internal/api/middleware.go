package api

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"historial-inventario/apps/api/internal/contexto"
	"historial-inventario/apps/api/internal/service"
)

const (
	esquemaCookie = "sesion"
	esquemaBearer = "bearer"
	// PermisoSesion indica que basta con estar autenticado.
	PermisoSesion = "sesion"
	metaPermiso   = "permiso"
)

// Permisos que declara este servicio.
const (
	PermisoHistorialConsultar  = "historial:consultar"
	PermisoInventarioConsultar = "inventario:consultar"
	PermisoInventarioOperar    = "inventario:operar"
	PermisoReportesOperar      = "reportes:operar"
)

type claveUsuario struct{}

func usuarioDe(ctx interface{ Value(any) any }) service.Usuario {
	u, _ := ctx.Value(claveUsuario{}).(service.Usuario)
	return u
}

func tienePermiso(u service.Usuario, permiso string) bool {
	return permiso == PermisoSesion || slices.Contains(u.Permisos, permiso)
}

// autenticacion valida el JWT (cookie de sesión o Authorization: Bearer) y el permiso que
// declara la operación en Metadata["permiso"]. Deja el usuario y el token en el contexto.
func autenticacion(api huma.API, v ValidadorToken, cookie string) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		permiso, _ := ctx.Operation().Metadata[metaPermiso].(string)
		if permiso == "" {
			next(ctx)
			return
		}
		token := ""
		if h := ctx.Header("Authorization"); strings.HasPrefix(h, "Bearer ") {
			token = strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
		} else if c, err := huma.ReadCookie(ctx, cookie); err == nil {
			token = c.Value
		}
		if token == "" {
			_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, "se requiere una sesión válida")
			return
		}
		u, err := v.Validar(token)
		if err != nil {
			slog.InfoContext(ctx.Context(), "token rechazado", "request_id", contexto.RequestID(ctx.Context()), "motivo", err.Error())
			_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, "se requiere una sesión válida")
			return
		}
		if !tienePermiso(u, permiso) {
			_ = huma.WriteErr(api, ctx, http.StatusForbidden, "requiere el permiso "+permiso)
			return
		}
		ctx = huma.WithContext(ctx, contexto.ConToken(ctx.Context(), token))
		next(huma.WithValue(ctx, claveUsuario{}, u))
	}
}

var requestIDValido = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

// conRequestID asigna X-Request-Id si no viene (o no es válido) y lo devuelve en la respuesta.
func conRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-Id")
		if !requestIDValido.MatchString(id) {
			b := make([]byte, 16)
			_, _ = rand.Read(b)
			id = hex.EncodeToString(b)
		}
		w.Header().Set("X-Request-Id", id)
		next.ServeHTTP(w, r.WithContext(contexto.ConRequestID(r.Context(), id)))
	})
}

type registroEstado struct {
	http.ResponseWriter
	estado int
}

func (r *registroEstado) WriteHeader(code int) {
	if r.estado == 0 {
		r.estado = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *registroEstado) Write(b []byte) (int, error) {
	if r.estado == 0 {
		r.estado = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

func (r *registroEstado) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// conLog escribe una línea JSON por request (DAS §8). Nunca registra cuerpo, cookies ni tokens.
func conLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inicio := time.Now()
		rw := &registroEstado{ResponseWriter: w}
		next.ServeHTTP(rw, r)
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			return
		}
		ruta := r.Pattern
		if ruta == "" {
			ruta = r.URL.Path
		}
		slog.LogAttrs(r.Context(), slog.LevelInfo, "request",
			slog.String("request_id", contexto.RequestID(r.Context())),
			slog.String("metodo", r.Method),
			slog.String("ruta", ruta),
			slog.Int("estado", rw.estado),
			slog.Int64("duracion_ms", time.Since(inicio).Milliseconds()),
		)
	})
}

// conCORS permite solo el origen FRONTEND_URL (con credenciales, para la cookie de sesión).
func conCORS(origen string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" && o == origen {
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", o)
			h.Set("Access-Control-Allow-Credentials", "true")
			h.Set("Access-Control-Expose-Headers", "X-Request-Id, Content-Disposition")
			h.Add("Vary", "Origin")
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				h.Set("Access-Control-Allow-Methods", "GET, POST, DELETE")
				h.Set("Access-Control-Allow-Headers", "Content-Type, Idempotency-Key, X-Request-Id")
				h.Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
