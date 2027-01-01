FROM golang:1.27.5 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY . .
RUN CGO_ENABLED=0 go test ./... && CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags="-s -w" -o /portal .
FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /roots.pem
ENV SSL_CERT_FILE=/roots.pem
COPY --from=build --chmod=0555 /portal /portal
USER 65532:65532
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/portal","health"]
ENTRYPOINT ["/portal"]
