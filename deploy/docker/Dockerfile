FROM golang:1.27.4-alpine AS build

WORKDIR /src
ARG GOPROXY=https://proxy.golang.org,direct
COPY go.mod go.sum ./
RUN go mod download

COPY main.go ./
COPY internal/ ./internal/
COPY pkg/ ./pkg/
RUN CGO_ENABLED=0 go build -mod=readonly -trimpath -ldflags="-s -w" -o /out/adv-api .

FROM alpine:3.23

RUN apk add --no-cache ca-certificates tzdata
ENV ADV_ENV=prod TZ=Asia/Shanghai
WORKDIR /app
COPY --from=build /out/adv-api /usr/local/bin/adv-api
USER 65532:65532

EXPOSE 8080
STOPSIGNAL SIGTERM
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD ["wget", "-q", "-T", "2", "-O", "/dev/null", "http://127.0.0.1:8080/healthz"]

ENTRYPOINT ["/usr/local/bin/adv-api"]
CMD ["-addr=0.0.0.0:8080", "-log-dir="]
