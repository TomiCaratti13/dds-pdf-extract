# dds-pdf-extract

TP Desarrollo de Software · UTN San Rafael · 2026.
Equipo: Tomás Caratti y Felipe Mora.

Base inicial ejecutable; las mejoras y experimentos se siguen en issues.
[Inicio, contratos, ejecución y reparto de tareas](https://github.com/TomiCaratti13/dds-pdf-platform).
[Issues](https://github.com/TomiCaratti13/dds-pdf-extract/issues).

La etapa 1 original se conserva en
[proyecto-software](https://github.com/felipemorarodrigo11-web/proyecto-software).

[Tablero del equipo](https://github.com/users/TomiCaratti13/projects/3) · [Reparto y dependencias](https://github.com/TomiCaratti13/dds-pdf-platform/blob/main/docs/team-plan.md)

## Desarrollo

Go 1.25 y compilador C para go-fitz. `go test -race ./...`, `go vet ./...`, `go run ./cmd/server`.
La alternativa reproducible es `docker build -t dds-pdf-extract .` y `docker run --rm -p 8081:8080 --cpus=1 --memory=512m dds-pdf-extract`.
PORT=8080, MAX_FILE_SIZE=12582912, MAX_INFLIGHT=1; configurar GOMAXPROCS=1 bajo una CPU.
POST /extract recibe PDF binario o multipart file; GET /health informa vida del proceso.
MuPDF usa un Document propio por solicitud y el semáforo se toma antes de leer el cuerpo.
[Licencia de go-fitz/MuPDF](LICENSE): AGPL-3.0.
