FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/tailgate ./cmd/tailgate

FROM alpine:3.25
RUN apk add --no-cache ca-certificates && addgroup -g 1000 tailgate && adduser -D -u 1000 -G tailgate tailgate
COPY --from=build /out/tailgate /usr/local/bin/tailgate
USER 1000:1000
ENV TAILGATE_CONFIG=/var/lib/tailgate/config.json \
    TAILGATE_PROXY_ADDR=127.0.0.1:18084 \
    TAILGATE_ADMIN_ADDR=127.0.0.1:18085
VOLUME ["/var/lib/tailgate"]
EXPOSE 18084 18085
ENTRYPOINT ["/usr/local/bin/tailgate"]
