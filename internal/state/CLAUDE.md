# internal/state: advertencias

- **El tiempo por etapa vive aquí (`Etapa`, `Etapas`) y no en `loop`:** `room` también mide y no puede importar `loop`. Escribe en `runs/_etapas/<id>.jsonl`, nunca en `runs/<id>`: esa carpeta es el rastro de que la tarea corrió aquí (`soltarSinRastro`) y medir el cuarto la creaba antes de tiempo. Etapas solapadas: `cuarto` incluye `dependencias`.
