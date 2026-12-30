// Package mockexternos simula los servicios de los que depende Historial e inventario
// (Ventas, Stock e Identidad) según los contratos TEMPORALES de contracts/externos/.
// Se usa en desarrollo local (cmd/mock-externos) y en las pruebas e2e. No se despliega.
package mockexternos

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"historial-inventario/apps/api/internal/externos/stock"
	"historial-inventario/apps/api/internal/externos/ventas"
)

const (
	ServicioVentas    = "ventas"
	ServicioStock     = "stock"
	ServicioProductos = "productos"
	ServicioIdentidad = "identidad"
)

// Producto es el subconjunto de GET /api/productos que Historial usa para
// completar sku y nombre en el inventario.
type Producto struct {
	ID     string `json:"id"`
	SKU    string `json:"sku"`
	Nombre string `json:"nombre"`
}

type Datos struct {
	Ventas      []ventas.Venta
	Existencias []stock.Existencia
	Productos   []Producto
}

type Mock struct {
	mu          sync.RWMutex
	ventas      []ventas.Venta
	existencias []stock.Existencia
	productos   []Producto
	llave       ed25519.PrivateKey
	kid         string
	retraso     map[string]time.Duration
	fallo       map[string]int
	encabezados map[string]http.Header
	llamadas    map[string]int
}

// Nuevo crea el mock. La semilla fija la llave de firma (tokens reproducibles entre reinicios).
func Nuevo(d Datos, semilla string) *Mock {
	s := sha256.Sum256([]byte(semilla))
	llave := ed25519.NewKeyFromSeed(s[:])
	kid := base64.RawURLEncoding.EncodeToString(s[:6])
	v := slices.Clone(d.Ventas)
	slices.SortStableFunc(v, func(a, b ventas.Venta) int { return a.Fecha.Compare(b.Fecha) })
	e := slices.Clone(d.Existencias)
	slices.SortStableFunc(e, func(a, b stock.Existencia) int { return strings.Compare(a.ProductoId.String(), b.ProductoId.String()) })
	pr := slices.Clone(d.Productos)
	return &Mock{
		ventas: v, existencias: e, productos: pr, llave: llave, kid: kid,
		retraso: map[string]time.Duration{}, fallo: map[string]int{},
		encabezados: map[string]http.Header{}, llamadas: map[string]int{},
	}
}

func (m *Mock) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/ventas", m.listarVentas)
	mux.HandleFunc("GET /api/ventas/{id}", m.obtenerVenta)
	mux.HandleFunc("GET /api/v1/existencias", m.listarExistencias)
	mux.HandleFunc("GET /api/productos", m.listarProductos)
	mux.HandleFunc("GET /.well-known/jwks.json", m.jwks)
	return mux
}

// ---------- Control desde pruebas ----------

// FijarRetraso hace que el servicio tarde d en responder (para probar timeouts).
func (m *Mock) FijarRetraso(servicio string, d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.retraso[servicio] = d
}

// FijarFallo hace que el servicio responda con ese estado HTTP (0 = normal).
func (m *Mock) FijarFallo(servicio string, estado int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.fallo[servicio] = estado
}

// FijarCantidad cambia la existencia de un producto (simula movimientos de stock).
func (m *Mock) FijarCantidad(productoID string, cantidad int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.existencias {
		if m.existencias[i].ProductoId.String() == productoID {
			m.existencias[i].Cantidad = cantidad
		}
	}
}

// QuitarProducto elimina un producto del stock.
func (m *Mock) QuitarProducto(productoID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.existencias = slices.DeleteFunc(m.existencias, func(e stock.Existencia) bool {
		return e.ProductoId.String() == productoID
	})
}

// UltimosEncabezados devuelve los encabezados de la última request recibida por el servicio.
func (m *Mock) UltimosEncabezados(servicio string) http.Header {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.encabezados[servicio].Clone()
}

// Llamadas devuelve cuántas requests recibió el servicio.
func (m *Mock) Llamadas(servicio string) int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.llamadas[servicio]
}

// ---------- Identidad ----------

// Token emite un JWT EdDSA como lo haría el servicio de identidad.
func (m *Mock) Token(sub, nombre string, permisos []string, ttl time.Duration) string {
	return m.TokenConExpiracion(sub, nombre, permisos, time.Now().Add(ttl))
}

func (m *Mock) TokenConExpiracion(sub, nombre string, permisos []string, exp time.Time) string {
	t := jwt.NewWithClaims(jwt.SigningMethodEdDSA, jwt.MapClaims{
		"sub": sub, "nombre": nombre, "permisos": permisos,
		"iat": time.Now().Unix(), "exp": exp.Unix(),
	})
	t.Header["kid"] = m.kid
	s, err := t.SignedString(m.llave)
	if err != nil {
		panic(err) // la llave es válida por construcción
	}
	return s
}

// TokenPerfil emite un token para uno de los perfiles de Perfiles.
func (m *Mock) TokenPerfil(perfil string) string {
	return m.Token("usuario-"+perfil, "Usuario "+perfil, Perfiles[perfil], 8*time.Hour)
}

func (m *Mock) jwks(w http.ResponseWriter, r *http.Request) {
	m.registrar(ServicioIdentidad, r)
	pub := m.llave.Public().(ed25519.PublicKey)
	responderJSON(w, http.StatusOK, map[string]any{"keys": []map[string]string{{
		"kty": "OKP", "crv": "Ed25519", "alg": "EdDSA", "use": "sig", "kid": m.kid,
		"x": base64.RawURLEncoding.EncodeToString(pub),
	}}})
}

// ---------- Ventas y Stock ----------

func (m *Mock) listarVentas(w http.ResponseWriter, r *http.Request) {
	if !m.preparar(ServicioVentas, w, r) {
		return
	}
	q := r.URL.Query()
	desde, err1 := time.Parse(time.RFC3339, q.Get("desde"))
	hasta, err2 := time.Parse(time.RFC3339, q.Get("hasta"))
	pagina, tamano, err3 := paginacion(q.Get("pagina"), q.Get("tamano"))
	if err1 != nil || err2 != nil || err3 != nil {
		problema(w, http.StatusBadRequest, "parámetros inválidos")
		return
	}
	m.mu.RLock()
	var enRango []ventas.Venta
	for _, v := range m.ventas {
		if !v.Fecha.Before(desde) && v.Fecha.Before(hasta) {
			enRango = append(enRango, v)
		}
	}
	m.mu.RUnlock()
	responderJSON(w, http.StatusOK, ventas.PaginaVentas{
		Items: pagina0(enRango, pagina, tamano), Pagina: int32(pagina), Tamano: int32(tamano),
		Total: int32(len(enRango)),
	})
}

func (m *Mock) obtenerVenta(w http.ResponseWriter, r *http.Request) {
	if !m.preparar(ServicioVentas, w, r) {
		return
	}
	id := r.PathValue("id")
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, v := range m.ventas {
		if v.Id.String() == id {
			responderJSON(w, http.StatusOK, v)
			return
		}
	}
	problema(w, http.StatusNotFound, "venta no encontrada")
}

func (m *Mock) listarExistencias(w http.ResponseWriter, r *http.Request) {
	if !m.preparar(ServicioStock, w, r) {
		return
	}
	limite, desplazamiento, err := paginacionV1(
		r.URL.Query().Get("limite"), r.URL.Query().Get("desplazamiento"))
	if err != nil {
		problema(w, http.StatusBadRequest, "parámetros inválidos")
		return
	}
	m.mu.RLock()
	items := desdeDesplazamiento(m.existencias, desplazamiento, limite)
	total := len(m.existencias)
	m.mu.RUnlock()
	responderJSON(w, http.StatusOK, stock.PaginaExistencias{
		Datos: &items, Total: int64(total),
	})
}

func (m *Mock) listarProductos(w http.ResponseWriter, r *http.Request) {
	if !m.preparar(ServicioProductos, w, r) {
		return
	}
	m.mu.RLock()
	productos := slices.Clone(m.productos)
	m.mu.RUnlock()
	responderJSON(w, http.StatusOK, map[string]any{
		"productos": productos, "total": len(productos),
	})
}

// preparar registra la llamada, aplica retraso/fallo simulados y exige el JWT reenviado.
func (m *Mock) preparar(servicio string, w http.ResponseWriter, r *http.Request) bool {
	m.registrar(servicio, r)
	m.mu.RLock()
	retraso, fallo := m.retraso[servicio], m.fallo[servicio]
	m.mu.RUnlock()
	if retraso > 0 {
		select {
		case <-time.After(retraso):
		case <-r.Context().Done():
			return false
		}
	}
	if fallo != 0 {
		problema(w, fallo, "falla simulada")
		return false
	}
	if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		problema(w, http.StatusUnauthorized, "falta el JWT del usuario")
		return false
	}
	return true
}

func (m *Mock) registrar(servicio string, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.encabezados[servicio] = r.Header.Clone()
	m.llamadas[servicio]++
}

func paginacion(p, t string) (int, int, error) {
	pagina, tamano := 1, 100
	var err error
	if p != "" {
		if pagina, err = strconv.Atoi(p); err != nil || pagina < 1 {
			return 0, 0, strconv.ErrRange
		}
	}
	if t != "" {
		if tamano, err = strconv.Atoi(t); err != nil || tamano < 1 || tamano > 200 {
			return 0, 0, strconv.ErrRange
		}
	}
	return pagina, tamano, nil
}

func pagina0[T any](items []T, pagina, tamano int) []T {
	ini := (pagina - 1) * tamano
	if ini >= len(items) {
		return []T{}
	}
	return slices.Clone(items[ini:min(ini+tamano, len(items))])
}

// paginacionV1 valida limite (1..100) y desplazamiento (0..1000000) de Stock v1.
func paginacionV1(limite, desplazamiento string) (int, int, error) {
	l, d := 20, 0
	var err error
	if limite != "" {
		if l, err = strconv.Atoi(limite); err != nil || l < 1 || l > 100 {
			return 0, 0, strconv.ErrRange
		}
	}
	if desplazamiento != "" {
		if d, err = strconv.Atoi(desplazamiento); err != nil || d < 0 || d > 1000000 {
			return 0, 0, strconv.ErrRange
		}
	}
	return l, d, nil
}

func desdeDesplazamiento[T any](items []T, desplazamiento, limite int) []T {
	if desplazamiento >= len(items) {
		return []T{}
	}
	return slices.Clone(items[desplazamiento:min(desplazamiento+limite, len(items))])
}

func responderJSON(w http.ResponseWriter, estado int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(estado)
	_ = json.NewEncoder(w).Encode(v)
}

func problema(w http.ResponseWriter, estado int, detalle string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(estado)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"title": http.StatusText(estado), "status": estado, "detail": detalle,
	})
}

// AgregarExistencia agrega un producto al stock (simula un producto nuevo).
func (m *Mock) AgregarExistencia(e stock.Existencia) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.existencias = append(m.existencias, e)
	slices.SortStableFunc(m.existencias, func(a, b stock.Existencia) int {
		return strings.Compare(a.ProductoId.String(), b.ProductoId.String())
	})
}
