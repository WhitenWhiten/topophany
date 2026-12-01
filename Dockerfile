FROM --platform=$BUILDPLATFORM golang:1.26.11-bookworm@sha256:ea47ee45f1284d60f9cc09cb2c3bb4f508c256b640bd8bb30342ff13d1adcb52 AS build
ARG TARGETOS
ARG TARGETARCH
ARG TOPO_VERSION=devel
WORKDIR /src
COPY go.mod ./
COPY cmd/ cmd/
COPY examples/ examples/
COPY internal/ internal/
RUN mkdir -p /out/data && CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" go build -trimpath \
    -ldflags="-X github.com/WhitenWhiten/topophany/internal/model.Version=$TOPO_VERSION" -o /out/topo ./cmd/topo

FROM scratch
LABEL org.opencontainers.image.source="https://github.com/WhitenWhiten/topophany"
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /usr/share/zoneinfo/ /usr/share/zoneinfo/
COPY --from=build /out/topo /usr/local/bin/topo
COPY LICENSE /usr/share/licenses/topophany/LICENSE
COPY --chown=65532:65532 --from=build /out/data/ /data/
USER 65532:65532
WORKDIR /data
ENTRYPOINT ["/usr/local/bin/topo"]
CMD ["--help"]
