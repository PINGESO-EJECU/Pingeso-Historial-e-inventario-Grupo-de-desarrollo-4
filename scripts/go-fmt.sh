#!/bin/sh
# Hook pre-commit: falla si hay archivos Go sin formatear y corre go vet.
cd apps/api || exit 1
sin_formato=$(gofmt -l .)
if [ -n "$sin_formato" ]; then
  echo "gofmt: archivos sin formatear (corre gofmt -w):"
  echo "$sin_formato"
  exit 1
fi
go vet ./...
