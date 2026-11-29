FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/dukaan ./cmd/dukaan

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata ffmpeg
COPY --from=build /out/dukaan /usr/local/bin/dukaan
ENV PORT=3000
EXPOSE 3000
HEALTHCHECK --interval=10s --timeout=3s --start-period=20s CMD wget -qO- http://127.0.0.1:3000/healthz || exit 1
CMD ["dukaan"]
