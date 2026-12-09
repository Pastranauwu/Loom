# internal/tui: advertencias

- **Los colores salen del tema (`AplicarTema`, `Temas`):** `root` lo aplica en cada comando desde `~/.loom/theme`. Nada de hex sueltos en la TUI: usa `presion`, `apagado`, `superficie`, `borde`, `temaActual.Fondo`.
- **El mapa cambia solo de vista (`EnObra`):** con algo pendiente, en curso o detenido, tarjetas con tareas (`VistaMapa`); con todo listo, el bosquejo por capas (`VistaArquitectura`), sin pruebas ni migraciones (`esAndamio`).
- **El avance de planeación se lee de `.loom/avance.log` (`leerAvance`), viejo de 10 min se ignora:** `cerrar` de `AnotarAvance` lo borra; si loom muere queda y caduca solo.
- **`listoLegible` solo traduce lo que reconoce (go test, pytest, vitest/jest, cargo):** lo demás va crudo; el comando real siempre se muestra debajo.
- **Commits de mantenimiento (chore, docs, refactor, build, ci, style) van en la mezcla de alerta y espera (`tipoGit`):** el tema trae tres acentos y ya son de feat, fix y test; en tinta no se distinguían.
