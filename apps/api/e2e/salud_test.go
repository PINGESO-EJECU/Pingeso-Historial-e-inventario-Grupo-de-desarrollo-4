package e2e

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestHealthcheck prueba el subcomando que usa el HEALTHCHECK de la imagen. La imagen es
// distroless (sin shell ni curl), así que Docker y Compose dependen de este código.
func TestHealthcheck(t *testing.T) {
	e := levantar(t, datosEscenario())
	u, err := url.Parse(e.URL)
	if err != nil {
		t.Fatal(err)
	}
	enError := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(enError.Close)
	urlError, _ := url.Parse(enError.URL)

	casos := []struct {
		nombre, puerto string
		esperado       int
	}{
		{"API en marcha", u.Port(), 0},
		{"puerto sin ningún proceso escuchando", puertoLibre(t), 1},
		{"/healthz responde 503", urlError.Port(), 1},
	}
	for _, c := range casos {
		cmd := exec.Command(binario, "healthcheck")
		cmd.Env = append(os.Environ(), "API_PORT="+c.puerto)
		codigo := 0
		if err := cmd.Run(); err != nil {
			var salida *exec.ExitError
			if !errors.As(err, &salida) {
				t.Fatalf("%s: no se pudo ejecutar el binario: %v", c.nombre, err)
			}
			codigo = salida.ExitCode()
		}
		if codigo != c.esperado {
			t.Errorf("%s: código de salida %d, se esperaba %d", c.nombre, codigo, c.esperado)
		}
	}
}

// TestMigrate prueba el comando de la imagen migrate (cmd/migrate) contra PostgreSQL real.
// crearBase ya lo usa con `up`; aquí se prueban el resto de los comandos y los errores.
func TestMigrate(t *testing.T) {
	dbURL := crearBase(t)
	pasos := []struct {
		nombre   string
		dbURL    string
		args     []string
		exito    bool
		contiene string
	}{
		{"estado después de migrar", dbURL, []string{"status"}, true, "applied    00002_filtros_actualizado_en.sql"},
		{"up de nuevo no hace nada", dbURL, []string{"up"}, true, "base de datos en la versión 2"},
		{"down revierte la última", dbURL, []string{"down"}, true, "revertida 00002_filtros_actualizado_en.sql"},
		{"estado después de revertir", dbURL, []string{"status"}, true, "pending    00002_filtros_actualizado_en.sql"},
		{"sin argumentos aplica lo pendiente", dbURL, nil, true, "aplicada 00002_filtros_actualizado_en.sql"},
		{"comando desconocido", dbURL, []string{"borrar-todo"}, false, "comando desconocido"},
		{"sin DATABASE_URL", "", []string{"up"}, false, "falta la variable DATABASE_URL"},
		{"base inalcanzable", "postgres://nadie:nada@127.0.0.1:1/x?sslmode=disable&connect_timeout=2", []string{"status"}, false, "migrate:"},
	}
	for _, p := range pasos {
		salida, err := migrar(p.dbURL, p.args...)
		if (err == nil) != p.exito || !strings.Contains(salida, p.contiene) {
			t.Errorf("%s: éxito=%v, salida:\n%s", p.nombre, err == nil, salida)
		}
	}

	// Carpeta de migraciones inexistente.
	cmd := exec.Command(binarioMigrate, "up")
	cmd.Env = append(os.Environ(), "DATABASE_URL="+dbURL, "MIGRACIONES_DIR=/no/existe")
	if salida, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(salida), "leer migraciones") {
		t.Errorf("carpeta inexistente: err=%v, salida:\n%s", err, salida)
	}
}
