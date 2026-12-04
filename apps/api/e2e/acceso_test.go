package e2e

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"historial-inventario/apps/api/internal/mockexternos"
)

// TestMatrizDeAcceso prueba cada endpoint con cada perfil (DAS §6). Un perfil no permitido
// recibe 403; uno permitido nunca recibe 401/403. Los perfiles son SUPUESTOS hasta que el
// Grupo 6 publique sus roles (ver internal/mockexternos/perfiles.go).
func TestMatrizDeAcceso(t *testing.T) {
	e := levantar(t, datosEscenario())
	idInexistente := mockexternos.IDDemo(0xE, 1).String()
	venta := mockexternos.IDDemo(0xB, 1).String()

	const (
		adm = "administrador"
		con = "contador"
		bod = "bodeguero"
		ven = "vendedor"
		sin = "sin-permisos"
	)
	casos := []struct {
		metodo, ruta string
		cuerpo       func(perfil string) any
		permitidos   []string
	}{
		{"GET", "/api/historial-ventas?desde=2026-11-01&hasta=2026-11-03", nil, []string{adm, con, ven}},
		{"GET", "/api/historial-ventas/resumen?desde=2026-11-01&hasta=2026-11-03", nil, []string{adm, con, ven}},
		{"GET", "/api/historial-ventas/" + venta, nil, []string{adm, con, ven}},
		{"GET", "/api/inventarios", nil, []string{adm, con, bod}},
		{"POST", "/api/cortes-inventario", func(string) any { return map[string]string{} }, []string{adm, bod}},
		{"GET", "/api/cortes-inventario", nil, []string{adm, con, bod}},
		{"GET", "/api/cortes-inventario/" + idInexistente, nil, []string{adm, con, bod}},
		{"GET", "/api/cortes-inventario/" + idInexistente + "/diferencias", nil, []string{adm, con, bod}},
		{"POST", "/api/reportes", func(string) any {
			return map[string]any{"tipo": "historial-ventas", "filtros_ventas": map[string]string{"desde": "2026-11-01", "hasta": "2026-11-03"}}
		}, []string{adm, con}},
		{"POST", "/api/reportes", func(string) any { return map[string]any{"tipo": "inventario"} }, []string{adm, con}},
		{"GET", "/api/reportes", nil, []string{adm, con}},
		{"GET", "/api/reportes/" + idInexistente, nil, []string{adm, con}},
		{"GET", "/api/reportes/" + idInexistente + "/archivo", nil, []string{adm, con}},
		{"POST", "/api/filtros-guardados", func(p string) any {
			return map[string]any{"nombre": "f-" + p, "tipo": "ventas", "ventas": map[string]string{}}
		}, []string{adm, con, ven}},
		{"POST", "/api/filtros-guardados", func(p string) any {
			return map[string]any{"nombre": "f-" + p, "tipo": "inventario", "inventario": map[string]string{}}
		}, []string{adm, con, bod}},
		{"GET", "/api/filtros-guardados", nil, []string{adm, con, bod, ven, sin}},
		{"PATCH", "/api/filtros-guardados/" + idInexistente, func(string) any {
			return map[string]any{"nombre": "x"}
		}, []string{adm, con, bod, ven, sin}},
		{"PATCH", "/api/filtros-guardados/" + idInexistente, func(string) any {
			return map[string]any{"ventas": map[string]string{}}
		}, []string{adm, con, ven}},
		{"PATCH", "/api/filtros-guardados/" + idInexistente, func(string) any {
			return map[string]any{"inventario": map[string]string{}}
		}, []string{adm, con, bod}},
		{"DELETE", "/api/filtros-guardados/" + idInexistente, nil, []string{adm, con, bod, ven, sin}},
	}

	for _, c := range casos {
		for _, perfil := range mockexternos.NombresPerfiles {
			var cuerpo any
			if c.cuerpo != nil {
				cuerpo = c.cuerpo(perfil)
			}
			nombre := fmt.Sprintf("%s %s como %s", c.metodo, c.ruta, perfil)
			res := e.Pedir(perfil, c.metodo, c.ruta, cuerpo)
			permitido := slices.Contains(c.permitidos, perfil)
			switch {
			case permitido && (res.Estado == http.StatusUnauthorized || res.Estado == http.StatusForbidden):
				t.Errorf("%s: esperaba acceso, obtuvo %d %s", nombre, res.Estado, recortar(res.Cuerpo))
			case !permitido && res.Estado != http.StatusForbidden:
				t.Errorf("%s: esperaba 403, obtuvo %d %s", nombre, res.Estado, recortar(res.Cuerpo))
			}
			if res.Estado >= 500 {
				t.Errorf("%s: error del servidor %d %s", nombre, res.Estado, recortar(res.Cuerpo))
			}
		}
		// Sin token: siempre 401.
		if res := e.Pedir("", c.metodo, c.ruta, nil); res.Estado != http.StatusUnauthorized {
			t.Errorf("%s %s sin token: esperaba 401, obtuvo %d", c.metodo, c.ruta, res.Estado)
		}
	}
}

// TestTokensInvalidos: firma ajena, expirado, sin sub, alg none y cookie de sesión.
func TestTokensInvalidos(t *testing.T) {
	e := levantar(t, datosEscenario())
	ajeno := mockexternos.Nuevo(mockexternos.Datos{}, "otra-llave")
	todos := mockexternos.Perfiles["administrador"]
	ruta := "/api/inventarios"

	casos := []struct {
		nombre string
		token  string
		estado int
	}{
		{"firmado con otra llave", ajeno.Token("u1", "Intruso", todos, time.Hour), 401},
		{"expirado hace 1 hora", e.Mock.TokenConExpiracion("u1", "Ana", todos, time.Now().Add(-time.Hour)), 401},
		{"sin sub", e.Mock.Token("", "Ana", todos, time.Hour), 401},
		{"alg none", "eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0.eyJzdWIiOiJ1MSIsInBlcm1pc29zIjpbImludmVudGFyaW86Y29uc3VsdGFyIl19.", 401},
		{"basura", "no-es-un-jwt", 401},
		{"válido", e.Mock.Token("u1", "Ana", todos, time.Hour), 200},
	}
	for _, c := range casos {
		res := e.Pedir("", "GET", ruta, nil, conEncabezado("Authorization", "Bearer "+c.token))
		if res.Estado != c.estado {
			t.Errorf("%s: esperaba %d, obtuvo %d %s", c.nombre, c.estado, res.Estado, res.Cuerpo)
		}
	}

	// La sesión del navegador llega en la cookie HttpOnly "sesion".
	res := e.Pedir("", "GET", ruta, nil, conEncabezado("Cookie", "sesion="+e.token["bodeguero"]))
	if res.Estado != http.StatusOK {
		t.Errorf("cookie de sesión: esperaba 200, obtuvo %d %s", res.Estado, res.Cuerpo)
	}
}

func recortar(b []byte) string {
	if len(b) > 160 {
		return string(b[:160]) + "…"
	}
	return string(b)
}
