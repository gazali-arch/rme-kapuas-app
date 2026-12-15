# Biner server dan alat akun, dijalankan sebagai pengguna non-root tanpa shell (distroless).
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSI=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSI}" -o /out/server ./cmd/server \
 && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/akun ./cmd/akun \
 && mkdir -p /out-brankas && touch /out-brankas/.keep

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ /app/
# Direktori Brankas Arsip A-Dinkes (isi berkas di luar static/); dimiliki pengguna nonroot agar volume dapat ditulis.
COPY --from=build --chown=65532:65532 /out-brankas/ /data/brankas/
ENV APP_ADDR=0.0.0.0:8080 APP_ENV=production APP_TRUST_PROXY=true APP_BRANKAS_DIR=/data/brankas
EXPOSE 8080
USER nonroot
ENTRYPOINT ["/app/server"]
