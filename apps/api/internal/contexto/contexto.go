// Package contexto guarda en el context.Context los datos de la request que deben
// propagarse a las llamadas hacia otros servicios (JWT del usuario y X-Request-Id).
package contexto

import "context"

type clave int

const (
	claveToken clave = iota
	claveRequestID
)

func ConToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, claveToken, token)
}

func Token(ctx context.Context) string {
	v, _ := ctx.Value(claveToken).(string)
	return v
}

func ConRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, claveRequestID, id)
}

func RequestID(ctx context.Context) string {
	v, _ := ctx.Value(claveRequestID).(string)
	return v
}
