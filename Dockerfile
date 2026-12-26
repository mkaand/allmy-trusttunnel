FROM node:24-bookworm-slim AS ui
WORKDIR /src/ui
COPY ui/package*.json ./
RUN npm ci --no-fund --no-audit
COPY ui/ ./
RUN npm run build

FROM golang:1.27.5-bookworm AS compile
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY internal/ internal/
COPY cmd/panel/ cmd/panel/
COPY --from=ui /src/cmd/panel/assets cmd/panel/assets
RUN CGO_ENABLED=1 go build -buildvcs=false -trimpath -ldflags="-s -w" -o /panel ./cmd/panel

FROM debian:bookworm-slim
COPY --from=compile /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=compile /panel /panel
USER 65532:65532
HEALTHCHECK --interval=45s --timeout=12s --start-period=15s CMD ["/panel","/settings.json","health"]
ENTRYPOINT ["/panel","/settings.json"]
