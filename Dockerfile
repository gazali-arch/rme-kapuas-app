# Biner server dan alat akun, dijalankan sebagai pengguna non-root tanpa shell (distroless).
# Typst CLI untuk PDF resmi (AGENTS 1, 5): image resmi typst dipatok versi dan digest (linux/amd64).
FROM ghcr.io/typst/typst:0.15.1@sha256:5410828f3b97f32fcc3eb95fed614c962d03f480f74cea06936540b95037d2ee AS typst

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
COPY --from=typst /bin/typst /usr/local/bin/typst
ENV APP_ADDR=0.0.0.0:8080 APP_ENV=production APP_TRUST_PROXY=true APP_TYPST_BIN=/usr/local/bin/typst APP_BRANKAS_DIR=/data/brankas
EXPOSE 8080
USER nonroot
ENTRYPOINT ["/app/server"]
