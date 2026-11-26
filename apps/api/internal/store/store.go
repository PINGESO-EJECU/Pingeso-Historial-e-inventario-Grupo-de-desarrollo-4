// Package store implementa service.Repositorio sobre PostgreSQL usando el código generado
// por sqlc (internal/repository). No contiene reglas de negocio.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"historial-inventario/apps/api/internal/repository"
	"historial-inventario/apps/api/internal/service"
)

type Store struct {
	pool *pgxpool.Pool
	q    *repository.Queries
}

var _ service.Repositorio = (*Store)(nil)

func Nuevo(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, q: repository.New(pool)}
}

// enTx ejecuta fn dentro de una transacción; hace rollback si fn devuelve error.
func (s *Store) enTx(ctx context.Context, fn func(q *repository.Queries) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("iniciar transacción: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // sin efecto tras Commit
	if err := fn(s.q.WithTx(tx)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar transacción: %w", err)
	}
	return nil
}

// auditar registra quién, qué y cuándo dentro de la misma transacción de la operación.
func auditar(ctx context.Context, q *repository.Queries, usuarioID, nombre, accion, entidad string,
	entidadID pgtype.UUID, extra map[string]any) error {
	detalle := map[string]any{"usuario_nombre": nombre}
	for k, v := range extra {
		detalle[k] = v
	}
	b, err := json.Marshal(detalle)
	if err != nil {
		return fmt.Errorf("serializar auditoría: %w", err)
	}
	err = q.InsertarAuditoria(ctx, repository.InsertarAuditoriaParams{
		UsuarioID: usuarioID, Accion: accion, Entidad: entidad, EntidadID: entidadID, Detalle: b,
	})
	if err != nil {
		return fmt.Errorf("insertar auditoría: %w", err)
	}
	return nil
}

func uuidDesde(s string) (pgtype.UUID, bool) {
	var u pgtype.UUID
	if err := u.Scan(s); err != nil {
		return pgtype.UUID{}, false
	}
	return u, true
}

func uuidTexto(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	b := u.Bytes
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func textoOpcional(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: s != ""}
}

func esViolacionUnica(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func sinFilas(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
