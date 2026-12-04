-- Fecha de la última modificación de un filtro guardado (PATCH /api/filtros-guardados/{id}).
-- Queda en NULL mientras el filtro no se haya modificado.

-- +goose Up
ALTER TABLE filtros_guardados ADD COLUMN actualizado_en timestamptz;

-- +goose Down
ALTER TABLE filtros_guardados DROP COLUMN actualizado_en;
