-- name: InsertarCorte :one
-- Si (creado_por, clave_idempotencia) ya existe no inserta y no devuelve filas.
INSERT INTO cortes_inventario (
    nota, creado_por, total_productos, total_unidades,
    productos_sin_stock, productos_bajo_stock, clave_idempotencia, hash_solicitud
) VALUES (
    sqlc.arg(nota), sqlc.arg(creado_por), sqlc.arg(total_productos), sqlc.arg(total_unidades),
    sqlc.arg(productos_sin_stock), sqlc.arg(productos_bajo_stock),
    sqlc.narg(clave_idempotencia), sqlc.arg(hash_solicitud)
)
ON CONFLICT ON CONSTRAINT cortes_inventario_clave_unica DO NOTHING
RETURNING *;

-- name: ObtenerCortePorClave :one
SELECT * FROM cortes_inventario
WHERE creado_por = sqlc.arg(creado_por) AND clave_idempotencia = sqlc.arg(clave_idempotencia);

-- name: InsertarItemsCorte :copyfrom
INSERT INTO cortes_inventario_items (corte_id, producto_id, sku, nombre, cantidad, stock_minimo)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ObtenerCorte :one
SELECT * FROM cortes_inventario WHERE id = $1;

-- name: ListarItemsCorte :many
SELECT * FROM cortes_inventario_items
WHERE corte_id = $1
ORDER BY nombre, sku, producto_id;

-- name: ListarCortes :many
SELECT * FROM cortes_inventario
ORDER BY creado_en DESC, id DESC
LIMIT sqlc.arg(limite) OFFSET sqlc.arg(desplazamiento);

-- name: ContarCortes :one
SELECT count(*) FROM cortes_inventario;
