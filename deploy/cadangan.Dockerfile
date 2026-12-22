# Image untuk layanan cadangan dan uji-pulih: postgres:16 (klien pg_dump/pg_restore) ditambah alat `age`.
# Dipilih `age` karena ada di repositori Debian (paket `age`), enkripsi dengan satu kunci publik pendek,
# dan tidak memerlukan keyring. Image postgres:16 tidak membawa `age`; gpg tidak dijamin ada di dalamnya.
FROM postgres:16
RUN apt-get update \
 && apt-get install -y --no-install-recommends age \
 && rm -rf /var/lib/apt/lists/*
