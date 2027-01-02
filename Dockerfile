FROM --platform=$BUILDPLATFORM golang:1.27 AS builder

ARG TARGETOS
ARG TARGETARCH

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY api ./api
COPY cmd ./cmd
COPY internal ./internal

RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -o /out/kalp ./cmd/kalp

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /out/kalp /usr/local/bin/kalp
COPY config/crd /etc/kalp/crds
COPY config/logging /etc/kalp/logging

ENTRYPOINT ["/usr/local/bin/kalp"]
