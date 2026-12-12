# Build: a static binary, with the module cache in its own layer so that
# changing the code does not download the dependencies again
FROM golang:1.26-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/social-network-api ./cmd \
    && mkdir /out/uploads

# Run: only the binary (with CA certificates for TLS to the database), no
# shell or compiler, as a user without privileges. The port comes from PORT
# (Render sets it) or -port, 5000 by default.
FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /app
COPY --from=build /out/social-network-api ./social-network-api
COPY --from=build --chown=nonroot:nonroot /out/uploads ./uploads

EXPOSE 5000
CMD ["/app/social-network-api"]
