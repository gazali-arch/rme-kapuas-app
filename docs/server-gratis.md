# Server dan subdomain gratis untuk uji coba

Pilihan yang dipakai: **Oracle Cloud Always Free** di region **Indonesia North (Batam)**, dengan subdomain sementara
**DuckDNS**, lalu pindah ke subdomain resmi **kapuaskab.go.id** dari Diskominfosantik. Data pasien tetap berada di
pusat data di Indonesia (lihat `docs/uji-coba-cloud.md` bagian 1).

## Mengapa Oracle Batam

| Layanan | Gratis | Region Indonesia | Catatan |
|---|---|---|---|
| Oracle Cloud Always Free | Tanpa batas waktu: VM ARM sampai 4 OCPU dan 24 GB RAM, disk 200 GB | Batam (`ap-batam-1`) | Kapasitas ARM kadang penuh; VM yang lama menganggur bisa diambil kembali Oracle |
| AWS Free Plan | Kredit sampai USD 200, maksimal 6 bulan | Jakarta | Berhenti setelah 6 bulan atau kredit habis |
| Google Cloud | VM gratis hanya di region Amerika Serikat | Ada region Jakarta, tetapi tidak gratis | Tidak memenuhi syarat lokasi data |

Sumber: [Oracle Free Tier](https://docs.oracle.com/iaas/Content/FreeTier/freetier.htm),
[region Batam](https://docs.oracle.com/iaas/releasenotes/oci/new-region-batam.htm),
[AWS Free Tier](https://aws.amazon.com/free/).

**Risiko layanan gratis** (PRD mewajibkan batasan layanan gratis dicatat sebagai risiko):
- Region utama (home region) dipilih **sekali** saat mendaftar dan tidak bisa diganti. Pilih **Indonesia North (Batam)**.
- Oracle dapat mengambil kembali VM Always Free yang lama sangat sepi. Saat uji coba di Puskesmas VM ini dipakai setiap
  hari, jadi risikonya kecil. Untuk menghilangkannya, akun bisa ditingkatkan ke *Pay As You Go*: sumber daya Always
  Free tetap gratis, hanya pemakaian di luar batas yang ditagih.
- Tidak ada jaminan layanan (SLA). Cadangan harian dan salinan ke luar server tetap wajib.

## Langkah 1: daftar Oracle Cloud (sekitar 15 menit)

1. Buka https://signup.cloud.oracle.com dan daftar dengan email dinas.
2. **Home Region: Indonesia North (Batam).**
3. Isi kartu debit atau kredit untuk verifikasi. Tidak ada tagihan selama memakai sumber daya Always Free.

## Langkah 2: buat VM

1. Menu **Compute → Instances → Create instance**.
2. **Image:** Canonical Ubuntu 24.04. **Shape:** Ampere `VM.Standard.A1.Flex`, 2 OCPU dan 12 GB RAM.
   Bila muncul pesan *Out of capacity*, coba lagi beberapa jam kemudian, atau pakai 1 OCPU dan 6 GB.
3. **Networking:** biarkan bawaan (VCN baru dengan subnet publik). Centang *Assign a public IPv4 address*.
4. **Add SSH keys:** pilih *Generate a key pair for me*, lalu **unduh kunci privat** dan simpan baik-baik.
5. Klik **Create**. Catat **Public IP address** setelah VM berjalan.
6. Buka port 80 dan 443: klik nama subnet → **Security List** bawaan → **Add Ingress Rules**:
   Source CIDR `0.0.0.0/0`, IP Protocol TCP, Destination Port Range `80,443`.

## Langkah 3: subdomain gratis sementara (DuckDNS)

1. Buka https://www.duckdns.org dan masuk dengan akun Google atau GitHub.
2. Ketik nama, misalnya `rme-kapuas`, lalu **add domain**. Hasilnya `rme-kapuas.duckdns.org`.
3. Isi kolom **current ip** dengan Public IP VM, lalu **update ip**.

Subdomain resmi: minta ke Diskominfosantik sebuah *A record*, misalnya `rme-uji.kapuaskab.go.id`, yang mengarah ke
Public IP yang sama. Setelah aktif, jalankan ulang langkah 4 dengan domain baru.

## Langkah 4: pasang aplikasi (satu perintah)

Di komputer Windows, buka PowerShell:

```powershell
ssh -i C:\Users\W11\Downloads\ssh-key-oracle.key ubuntu@<PUBLIC_IP>
```

Ganti nama berkas kunci sesuai hasil unduhan di langkah 2. Bila muncul pesan izin berkas kunci terlalu terbuka,
jalankan dulu `icacls C:\Users\W11\Downloads\ssh-key-oracle.key /inheritance:r /grant:r "$($env:USERNAME):R"`.

Setelah masuk ke server, jalankan:

```bash
sudo apt-get install -y git
sudo git clone https://github.com/gazali-arch/rme-kapuas-app.git /opt/rme-kapuas-app
sudo RME_VERSI=v0.1.0 BACKUP_AGE_RECIPIENT=age1... bash /opt/rme-kapuas-app/deploy/pasang-server.sh rme-kapuas.duckdns.org
```

Ganti `v0.1.0` dengan tag rilis yang sudah ditinjau, dan `age1...` dengan kunci publik cadangan. Rincian:
`docs/catatan-deploy-p0.md`.

Skrip memasang Docker, membuka port, mengambil kode, membuat kata sandi database dan kunci TOTP acak, lalu menjalankan
aplikasi dengan HTTPS. Di akhir skrip tampil `DB_PASSWORD` dan `APP_TOTP_KEY`: **salin ke tempat aman** di luar server.

Buka `https://rme-kapuas.duckdns.org`, lalu buat akun petugas sesuai `docs/uji-coba-cloud.md` bagian 3.

## Memperbarui aplikasi

Jalankan perintah yang sama di langkah 4. Konfigurasi lama dipakai ulang, aplikasi diperbarui ke versi terbaru di
`main`. Lakukan di luar jam pelayanan karena petugas perlu masuk ulang.
