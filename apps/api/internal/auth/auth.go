// Package auth valida los JWT emitidos por el servicio de identidad (Grupo 6) usando su
// JWKS (AUTH_JWKS_URL). Este servicio nunca emite tokens ni conoce llaves privadas.
package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"

	"historial-inventario/apps/api/internal/service"
)

// Claims que este servicio lee del JWT (ver contracts/externos/identidad.yaml).
type Claims struct {
	Nombre   string   `json:"nombre"`
	Permisos []string `json:"permisos"`
	jwt.RegisteredClaims
}

var ErrTokenInvalido = errors.New("token inválido")

type Validador struct {
	keyfunc jwt.Keyfunc
	parser  *jwt.Parser
}

// NuevoValidador descarga y mantiene en caché el JWKS (se refresca ante un kid desconocido).
func NuevoValidador(ctx context.Context, jwksURL string) (*Validador, error) {
	k, err := keyfunc.NewDefaultCtx(ctx, []string{jwksURL})
	if err != nil {
		return nil, fmt.Errorf("jwks: %w", err)
	}
	return NuevoValidadorConKeyfunc(k.Keyfunc), nil
}

func NuevoValidadorConKeyfunc(kf jwt.Keyfunc) *Validador {
	return &Validador{
		keyfunc: kf,
		parser: jwt.NewParser(
			jwt.WithValidMethods([]string{"EdDSA", "RS256"}),
			jwt.WithExpirationRequired(),
			jwt.WithLeeway(30*time.Second),
		),
	}
}

// Validar verifica firma, algoritmo y expiración y devuelve el usuario del token.
func (v *Validador) Validar(token string) (service.Usuario, error) {
	var c Claims
	if _, err := v.parser.ParseWithClaims(token, &c, v.keyfunc); err != nil {
		return service.Usuario{}, fmt.Errorf("%w: %v", ErrTokenInvalido, err)
	}
	if c.Subject == "" {
		return service.Usuario{}, fmt.Errorf("%w: falta sub", ErrTokenInvalido)
	}
	return service.Usuario{ID: c.Subject, Nombre: c.Nombre, Permisos: c.Permisos}, nil
}
