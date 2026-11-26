// Package externos contiene los clientes hacia los servicios de los que depende este
// servicio. El código *.gen.go lo genera oapi-codegen desde contracts/externos/*.yaml.
package externos

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"historial-inventario/apps/api/internal/contexto"
)

// NuevoClienteHTTP devuelve un cliente con timeout explícito (DAS §2: 5 s por defecto).
func NuevoClienteHTTP(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			MaxIdleConnsPerHost: 16,
			IdleConnTimeout:     90 * time.Second,
		},
	}
}

// Propagar agrega a la request saliente el JWT del usuario y el X-Request-Id (DAS §2).
func Propagar(ctx context.Context, req *http.Request) error {
	if t := contexto.Token(ctx); t != "" {
		req.Header.Set("Authorization", "Bearer "+t)
	}
	if id := contexto.RequestID(ctx); id != "" {
		req.Header.Set("X-Request-Id", id)
	}
	req.Header.Set("Accept", "application/json, application/problem+json")
	return nil
}

// EsTimeout indica si el error se debe a que el otro servicio no respondió a tiempo.
func EsTimeout(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}
