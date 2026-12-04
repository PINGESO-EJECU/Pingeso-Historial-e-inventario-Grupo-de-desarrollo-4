-- name: InsertarFiltro :one
INSERT INTO filtros_guardados (usuario_id, nombre, tipo, filtros)
VALUES (sqlc.arg(usuario_id), sqlc.arg(nombre), sqlc.arg(tipo), sqlc.arg(filtros))
RETURNING *;

-- name: ListarFiltros :many
SELECT * FROM filtros_guardados
WHERE usuario_id = sqlc.arg(usuario_id)
  AND (sqlc.narg(tipo)::text IS NULL OR tipo = sqlc.narg(tipo)::text)
ORDER BY tipo, lower(nombre), id;

-- name: EliminarFiltro :execrows
DELETE FROM filtros_guardados
WHERE id = sqlc.arg(id) AND usuario_id = sqlc.arg(usuario_id);

-- name: ObtenerFiltro :one
SELECT * FROM filtros_guardados
WHERE id = sqlc.arg(id) AND usuario_id = sqlc.arg(usuario_id);

-- name: ActualizarFiltro :one
-- Solo cambia los campos que vienen (NULL = sin cambio). El tipo no se puede cambiar.
UPDATE filtros_guardados
SET nombre         = COALESCE(sqlc.narg(nombre)::text, nombre),
    filtros        = COALESCE(sqlc.narg(filtros)::jsonb, filtros),
    actualizado_en = now()
WHERE id = sqlc.arg(id) AND usuario_id = sqlc.arg(usuario_id)
RETURNING *;
