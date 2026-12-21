# syntax=docker/dockerfile:1
# Builds one app binary: docker build --build-arg APP={{default_app}} -t {{project}}-{{default_app}} .

FROM golang:{{go_toolchain_version}}-bookworm AS builder
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG APP={{default_app}}
RUN CGO_ENABLED=0 GOOS=linux go build -mod=readonly -trimpath -o /out/app "./cmd/${APP}"

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /out/app /usr/local/bin/app
USER nonroot:nonroot
ENV APP_HTTP_ADDR=0.0.0.0:8080
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/app"]
