package loop

import "github.com/Pastranauwu/loom/internal/task"

// El parser de salidas de prueba vive en task para que la esclusa de
// entrada (gate, que loop importa) use el mismo criterio de "no corrió
// ninguna prueba" sin ciclo de imports.

// ParseTestCounts delega en task.ParseTestCounts.
func ParseTestCounts(salida string) (pasaron, fallaron *int) { return task.ParseTestCounts(salida) }

// SinPruebas delega en task.SinPruebas.
func SinPruebas(salida string) bool { return task.SinPruebas(salida) }

// PruebaNoCorrio delega en task.PruebaNoCorrio.
func PruebaNoCorrio(cmd string, code *int, salida string) bool {
	return task.PruebaNoCorrio(cmd, code, salida)
}
