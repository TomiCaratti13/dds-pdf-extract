FROM golang:1.25-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=1 go test ./... && CGO_ENABLED=1 go build -trimpath -o /extract ./cmd/server
FROM debian:bookworm-slim
RUN useradd --uid 10001 --create-home service
COPY --from=build /extract /usr/local/bin/extract
USER service
EXPOSE 8080
CMD ["/usr/local/bin/extract"]
