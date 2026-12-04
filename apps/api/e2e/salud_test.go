package e2e

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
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
