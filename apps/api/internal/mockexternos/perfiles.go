package mockexternos

// Perfiles SUPUESTOS hasta que el Grupo 6 (identidad) publique sus roles. Cada perfil es el
// conjunto de permisos que el servicio de identidad pondría en el claim "permisos".
// La matriz de acceso de e2e/acceso_test.go se prueba con estos perfiles.
var Perfiles = map[string][]string{
	"administrador": {"historial:consultar", "inventario:consultar", "inventario:operar", "reportes:operar"},
	"contador":      {"historial:consultar", "inventario:consultar", "reportes:operar"},
	"bodeguero":     {"inventario:consultar", "inventario:operar"},
	"vendedor":      {"historial:consultar"},
	"sin-permisos":  {},
}

// NombresPerfiles en orden estable.
var NombresPerfiles = []string{"administrador", "contador", "bodeguero", "vendedor", "sin-permisos"}
