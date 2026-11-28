# Imagem do servidor da bancada (METODOLOGIA.md, 3.3.6; decisão D5).
#   docker build -f bench/server.Dockerfile -t fpsac-server .
# Executado pelo orquestrador com --cpuset-cpus, --memory e GOMAXPROCS=2.
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod ./
COPY internal ./internal
COPY server ./server
COPY tools ./tools
RUN CGO_ENABLED=0 go build -trimpath -o /out/server ./server/cmd/server && \
    CGO_ENABLED=0 go build -trimpath -o /out/probe ./tools/probe

FROM debian:stable-slim
RUN apt-get update && apt-get install -y --no-install-recommends tcpdump iproute2 && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/server /out/probe /usr/local/bin/
COPY maps /fpsac/maps
WORKDIR /fpsac
# Mapa e traços vêm montados em /fpsac; logs em /run-out.
ENTRYPOINT ["/usr/local/bin/server"]
