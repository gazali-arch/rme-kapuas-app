package loket

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // zona waktu tertanam agar Asia/Jakarta tersedia di semua mesin
)

// WIB adalah zona waktu tampilan (AGENTS Bagian 2).
var WIB *time.Location

func init() {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*3600)
	}
	WIB = loc
}

// DesaOpsi adalah satu pilihan desa/kelurahan pada formulir.
type DesaOpsi struct {
	Nama, Kecamatan, Puskesmas string
	Kode                       string // kode desa/kelurahan (wilayah-kerja.csv), kunci tabel sasaran
}

func readCSV(fsys fs.FS, name string) ([]map[string]string, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, fmt.Errorf("buka %s: %w", name, err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("baca %s: %w", name, err)
	}
	if len(rows) == 0 {
		return nil, errors.New("berkas kosong: " + name)
	}
	out := make([]map[string]string, 0, len(rows)-1)
	for _, r := range rows[1:] {
		m := map[string]string{}
		for i, h := range rows[0] {
			if i < len(r) {
				m[h] = r[i]
			}
		}
		out = append(out, m)
	}
	return out, nil
}

func loadTarif(fsys fs.FS) ([]Tarif, error) {
	rows, err := readCSV(fsys, "data/tarif/tarif-puskesmas.csv")
	if err != nil {
		return nil, err
	}
	out := make([]Tarif, 0, len(rows))
	for _, r := range rows {
		n, err := strconv.Atoi(r["tarif"])
		if err != nil {
			return nil, fmt.Errorf("tarif %s: nilai tidak valid", r["kode"])
		}
		out = append(out, Tarif{Kode: r["kode"], Kelompok: r["kelompok"], Uraian: r["uraian"], Satuan: r["satuan"], Catatan: r["catatan"], BerlakuSejak: r["berlaku_sejak"], Tarif: n})
	}
	return out, nil
}

// loadTarifSensitif membaca kode tarif sensitif (HIV, sifilis, hepatitis, TB, NAPZA). Kode ini tidak boleh tampil
// dengan nama tesnya kepada Kasir (AGENTS.md Bagian 3, aturan pemisahan data).
func loadTarifSensitif(fsys fs.FS) (map[string]bool, error) {
	rows, err := readCSV(fsys, "data/tarif/tarif-sensitif.csv")
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(rows))
	for _, r := range rows {
		if r["kode"] != "" {
			out[r["kode"]] = true
		}
	}
	return out, nil
}

// periksaSensitif memastikan setiap kode tarif sensitif ada di tarif aktif. Kode yang hilang membuat penyamaran
// berhenti diam-diam, jadi server menolak start.
func periksaSensitif(sensitif map[string]bool, tarif []Tarif) error {
	ada := make(map[string]bool, len(tarif))
	for _, t := range tarif {
		ada[t.Kode] = true
	}
	var hilang []string
	for k := range sensitif {
		if !ada[k] {
			hilang = append(hilang, k)
		}
	}
	if len(hilang) > 0 {
		sort.Strings(hilang)
		return fmt.Errorf("kode tarif sensitif tidak ada di tarif aktif: %s", strings.Join(hilang, ", "))
	}
	return nil
}

func loadUnits(fsys fs.FS) ([]Unit, error) {
	rows, err := readCSV(fsys, "data/wilayah/puskesmas.csv")
	if err != nil {
		return nil, err
	}
	out := make([]Unit, 0, len(rows))
	for _, r := range rows {
		out = append(out, Unit{ID: r["id"], Nama: "Puskesmas " + r["nama"], Kemampuan: r["kemampuan"], Karakteristik: r["karakteristik"], Kode: r["kode"],
			Alamat: r["alamat"], Kecamatan: r["kecamatan"], Lat: r["lat"], Lon: r["lon"]})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Nama < out[j].Nama })
	return out, nil
}

// TitikLayanan adalah satu titik layanan jejaring desa: Pustu, Polindes, atau Poskesdes (Kepbup UPKDK).
type TitikLayanan struct {
	ID, Kategori, Nama, KodeDesa string
}

func loadTitik(fsys fs.FS) ([]TitikLayanan, error) {
	rows, err := readCSV(fsys, "data/wilayah/upkdk.csv")
	if err != nil {
		return nil, err
	}
	out := make([]TitikLayanan, 0, len(rows))
	for _, r := range rows {
		out = append(out, TitikLayanan{ID: r["id"], Kategori: r["kategori"], Nama: r["nama"], KodeDesa: r["kode_desa"]})
	}
	return out, nil
}

// PosyanduOpsi adalah satu Posyandu (data/wilayah/posyandu.csv).
type PosyanduOpsi struct{ ID, Nama, KodeDesa string }

func loadPosyandu(fsys fs.FS) ([]PosyanduOpsi, error) {
	rows, err := readCSV(fsys, "data/wilayah/posyandu.csv")
	if err != nil {
		return nil, err
	}
	out := make([]PosyanduOpsi, 0, len(rows))
	for _, r := range rows {
		out = append(out, PosyanduOpsi{ID: r["id"], Nama: r["nama"], KodeDesa: r["kode_desa"]})
	}
	return out, nil
}

func loadDesa(fsys fs.FS) ([]DesaOpsi, error) {
	rows, err := readCSV(fsys, "data/wilayah/wilayah-kerja.csv")
	if err != nil {
		return nil, err
	}
	out := make([]DesaOpsi, 0, len(rows))
	for _, r := range rows {
		out = append(out, DesaOpsi{Nama: r["desa"], Kecamatan: r["kecamatan"], Puskesmas: "Puskesmas " + r["puskesmas"], Kode: r["kode_desa"]})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kecamatan != out[j].Kecamatan {
			return out[i].Kecamatan < out[j].Kecamatan
		}
		return out[i].Nama < out[j].Nama
	})
	return out, nil
}

// Daftar poli contoh. Jadwal mengikuti jam pelayanan rawat jalan (lihat jamHari);
// UGD buka 24 jam dan hanya ada pada Puskesmas Rawat Inap.
var daftarPoli = []Poli{
	{Kode: "UMUM", Nama: "Poli Umum", Prefix: "U", Ikon: "stethoscope", Nakes: []string{"dr. Contoh A", "dr. Contoh B"}, Dokter: true, Jenis: "Sakit"},
	{Kode: "KIA", Nama: "Poli KIA dan KB", Prefix: "K", Ikon: "baby", Nakes: []string{"Bd. Contoh C", "Bd. Contoh D"}, Dokter: false, Jenis: "Sakit"},
	{Kode: "ANAK", Nama: "Poli Anak (MTBS)", Prefix: "M", Ikon: "hand-heart", Nakes: []string{"Ns. Contoh E"}, Dokter: false, Jenis: "Sakit"},
	{Kode: "GIGI", Nama: "Poli Gigi dan Mulut", Prefix: "G", Ikon: "tooth", Nakes: []string{"drg. Contoh F"}, Dokter: true, Jenis: "Sakit"},
	{Kode: "PTM", Nama: "Poli PTM dan Lansia", Prefix: "P", Ikon: "activity", Nakes: []string{"dr. Contoh A", "Ns. Contoh G"}, Dokter: true, Jenis: "Sakit"},
	{Kode: "TB", Nama: "Poli TB dan Paru", Prefix: "T", Ikon: "bug", Nakes: []string{"Ns. Contoh H"}, Dokter: false, Jenis: "Sakit", Sensitif: true},
	{Kode: "SEHAT", Nama: "Layanan Sehat dan CKG", Prefix: "S", Ikon: "badge-check", Nakes: []string{"Ns. Contoh E", "Bd. Contoh C", "ATLM Contoh I"}, Dokter: false, Jenis: "Sehat",
		Keterangan: "Dilayani perawat, bidan, dan ATLM. Tidak memakai kuota dokter."},
	{Kode: "UGD", Nama: "UGD dan PONED", Prefix: "D", Ikon: "ambulance", Nakes: []string{"dr. Jaga Contoh", "Ns. Jaga Contoh", "Bd. Jaga Contoh"}, Dokter: true, Jenis: "Sakit", HanyaRanap: true, Duapuluhempat: true,
		Keterangan: "Layanan 24 jam hanya pada Puskesmas Rawat Inap."},
	{Kode: "PUSTU", Nama: "Pustu / UPKDK", Prefix: "J", Ikon: "house", Jenis: "Sakit", Jejaring: true,
		Keterangan: "Layanan di titik jejaring desa. Didaftarkan nakes Pustu sendiri, tidak tampil di Loket dan TV Puskesmas."},
}
