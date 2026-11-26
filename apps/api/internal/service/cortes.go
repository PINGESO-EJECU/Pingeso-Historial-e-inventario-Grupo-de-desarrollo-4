package service

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// Corte es una foto del inventario restante en un instante, guardada en la base propia.
// Permite comparar el inventario actual contra un momento anterior (p. ej. cierre de mes).
type Corte struct {
	ID            string
	Nota          string
	CreadoPor     string
	CreadoEn      time.Time
	Resumen       ResumenInventario
	Items         []ItemCorte // solo se llena al obtener un corte por id
	HashSolicitud string
}

type ItemCorte struct {
	ProductoID  string
	SKU         string
	Nombre      string
	Cantidad    int64
	StockMinimo int64
}

type NuevoCorte struct {
	Nota              string
	CreadoPor         string
	NombreUsuario     string
	ClaveIdempotencia string
	HashSolicitud     string
	Resumen           ResumenInventario
	Items             []ItemCorte
}

// hashSolicitud identifica el contenido de una solicitud para detectar que una clave de
// idempotencia se reutilizó con otra solicitud.
func hashSolicitud(v any) string {
	b, _ := json.Marshal(v) // los tipos que se pasan aquí siempre serializan
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// verificarRepeticion decide qué hacer cuando la clave de idempotencia ya existía.
func verificarRepeticion(hashGuardado, hashNuevo string) error {
	if hashGuardado != hashNuevo {
		return ErrConflicto("la Idempotency-Key ya se usó con una solicitud distinta")
	}
	return nil
}

// CrearCorte toma una foto del inventario actual. Con la misma Idempotency-Key y la misma
// solicitud devuelve el corte ya creado (creado=false) en vez de crear otro.
func (s *Servicio) CrearCorte(ctx context.Context, u Usuario, nota, clave string) (Corte, bool, error) {
	nota = strings.TrimSpace(nota)
	if len(nota) > 500 {
		return Corte{}, false, ErrValidacion("nota", "nota admite hasta 500 caracteres")
	}
	hash := hashSolicitud(struct {
		Operacion string `json:"operacion"`
		Nota      string `json:"nota"`
	}{"corte-inventario", nota})

	existencias, err := s.traerExistencias(ctx)
	if err != nil {
		return Corte{}, false, err
	}
	items := make([]ItemCorte, len(existencias))
	for i, e := range existencias {
		items[i] = ItemCorte{
			ProductoID: e.ProductoID, SKU: e.SKU, Nombre: e.Nombre,
			Cantidad: e.Cantidad, StockMinimo: e.StockMinimo,
		}
	}
	corte, creado, err := s.repo.CrearCorte(ctx, NuevoCorte{
		Nota:              nota,
		CreadoPor:         u.ID,
		NombreUsuario:     u.Nombre,
		ClaveIdempotencia: clave,
		HashSolicitud:     hash,
		Resumen:           resumirInventario(existencias),
		Items:             items,
	})
	if err != nil {
		return Corte{}, false, err
	}
	if !creado {
		if err := verificarRepeticion(corte.HashSolicitud, hash); err != nil {
			return Corte{}, false, err
		}
	}
	return corte, creado, nil
}

func (s *Servicio) ObtenerCorte(ctx context.Context, id string) (Corte, error) {
	return s.repo.ObtenerCorte(ctx, id)
}

func (s *Servicio) ListarCortes(ctx context.Context, p Paginacion) ([]Corte, int, error) {
	return s.repo.ListarCortes(ctx, p)
}

// Estados de una diferencia entre un corte y el inventario actual.
const (
	DiferenciaAumento     = "aumento"
	DiferenciaDisminucion = "disminucion"
	DiferenciaNuevo       = "nuevo"     // el producto no existía en el corte
	DiferenciaEliminado   = "eliminado" // el producto ya no aparece en stock
)

type DiferenciaProducto struct {
	ProductoID     string
	SKU            string
	Nombre         string
	CantidadCorte  int64
	CantidadActual int64
	Diferencia     int64
	Estado         string
}

type DiferenciasCorte struct {
	Corte             Corte
	Items             []DiferenciaProducto // solo productos con cambios
	VariacionUnidades int64
}

// DiferenciasCorte compara un corte con el inventario restante actual.
func (s *Servicio) DiferenciasCorte(ctx context.Context, id string) (DiferenciasCorte, error) {
	corte, err := s.repo.ObtenerCorte(ctx, id)
	if err != nil {
		return DiferenciasCorte{}, err
	}
	actuales, err := s.traerExistencias(ctx)
	if err != nil {
		return DiferenciasCorte{}, err
	}
	enCorte := make(map[string]ItemCorte, len(corte.Items))
	for _, it := range corte.Items {
		enCorte[strings.ToLower(it.ProductoID)] = it
	}
	var difs []DiferenciaProducto
	for _, e := range actuales {
		clave := strings.ToLower(e.ProductoID)
		previo, estaba := enCorte[clave]
		delete(enCorte, clave)
		d := DiferenciaProducto{
			ProductoID: e.ProductoID, SKU: e.SKU, Nombre: e.Nombre,
			CantidadCorte: previo.Cantidad, CantidadActual: e.Cantidad,
			Diferencia: e.Cantidad - previo.Cantidad,
		}
		switch {
		case !estaba:
			d.Estado = DiferenciaNuevo
		case d.Diferencia > 0:
			d.Estado = DiferenciaAumento
		case d.Diferencia < 0:
			d.Estado = DiferenciaDisminucion
		default:
			continue
		}
		difs = append(difs, d)
	}
	for _, it := range enCorte {
		difs = append(difs, DiferenciaProducto{
			ProductoID: it.ProductoID, SKU: it.SKU, Nombre: it.Nombre,
			CantidadCorte: it.Cantidad, Diferencia: -it.Cantidad, Estado: DiferenciaEliminado,
		})
	}
	slices.SortFunc(difs, func(a, b DiferenciaProducto) int {
		return cmp.Or(
			strings.Compare(strings.ToLower(a.Nombre), strings.ToLower(b.Nombre)),
			strings.Compare(a.ProductoID, b.ProductoID),
		)
	})
	res := DiferenciasCorte{Corte: corte, Items: difs}
	res.Corte.Items = nil
	for _, d := range difs {
		res.VariacionUnidades += d.Diferencia
	}
	return res, nil
}
