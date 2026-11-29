# 可选的容器构建路径；生产主路径为 systemd + 单二进制。
FROM golang:1.23-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/armed ./cmd/armed

FROM gcr.io/distroless/static-debian12:nonroot

ENV ARMED_HTTP_ADDR=0.0.0.0:8080 \
    ARMED_MEDIA_ROOT=/data/media

COPY --from=build /out/armed /armed

EXPOSE 8080
VOLUME ["/data/media"]

ENTRYPOINT ["/armed", "serve"]
