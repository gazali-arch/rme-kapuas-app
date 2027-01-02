package posyandu

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/impor"
)

// masaPratinjau: hasil pratinjau disimpan di memori server paling lama 30 menit sambil menunggu kader menekan Simpan.
// Berkas unggahan sendiri sudah dihapus setelah dibaca.
const masaPratinjau = 30 * time.Minute

type barisSiap struct {
	PasienID, JK, Tanggal string
	Bulan                 int
	Waktu                 time.Time
	Isian                 map[string]string
}

type sesiImpor struct {
	UserID, Unit, Pos, Kelompok, Berkas string
	Baris                               map[int]barisSiap
	Dibuat                              time.Time
}

// BarisPratinjau adalah satu baris tabel pratinjau impor.
type BarisPratinjau struct {
	Nomor   int
	Nama    string
	Tanggal string
	Status  string // hijau, kuning, merah
	Pesan   []string
}

type pencatatImpor struct {
	s        *Store
	oleh     audit.Pelaku
	kelompok string
	pos      string
}

func (p pencatatImpor) CatatImpor(_ context.Context, e impor.EntriAudit) error {
	if p.s.Audit != nil {
		p.s.Audit(p.oleh, fmt.Sprintf("%s pratinjau posyandu %s berkas=%s hijau=%d kuning=%d merah=%d sumber=%s",
			e.Aksi, p.kelompok, e.NamaBerkas, e.JumlahHijau, e.JumlahKuning, e.JumlahMerah, SumberImpor), p.pos)
	}
	return nil
}

func (h *Handler) imporHalaman(w http.ResponseWriter, r *http.Request) {
	d, _ := h.konteks(r, "Impor Excel · e-Posyandu")
	if !d.Ada {
		http.Redirect(w, r, "/rme/posyandu", http.StatusSeeOther)
		return
	}
	q := r.URL.Query()
	if n, err := strconv.Atoi(q.Get("ok")); err == nil && n >= 0 {
		d.Berhasil = fmt.Sprintf("%d baris tersimpan dari impor Excel.", n)
		if m, err := strconv.Atoi(q.Get("sudah")); err == nil && m > 0 {
			d.Berhasil += fmt.Sprintf(" %d baris sudah pernah diimpor dan dilewati.", m)
		}
	}
	if g := q.Get("galat"); g != "" && len(g) < 300 {
		d.Pesan = g
	}
	h.render(w, http.StatusOK, "posyandu_impor", d)
}

func (h *Handler) imporTemplat(w http.ResponseWriter, r *http.Request) {
	d, _ := h.konteks(r, "e-Posyandu")
	k, ok := h.s.M.KelompokByKode(strings.TrimSuffix(r.PathValue("berkas"), ".xlsx"))
	if !d.Ada || !ok {
		http.NotFound(w, r)
		return
	}
	b, err := h.s.M.BuatTemplat(k.Kode)
	if err != nil {
		log.Printf("template impor Posyandu: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="template-posyandu-`+strings.ToLower(k.Kode)+`.xlsx"`)
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(b); err != nil {
		log.Printf("tulis template impor Posyandu: %v", err)
	}
}

func (h *Handler) imporGalat(w http.ResponseWriter, r *http.Request, pesan string) {
	http.Redirect(w, r, "/rme/posyandu/impor?galat="+urlQuery(pesan), http.StatusSeeOther) // #nosec G710 -- jalur lokal, pesan disandikan
}

func pesanImpor(err error) string {
	var kurang *impor.KekuranganKolomError
	switch {
	case errors.As(err, &kurang):
		return "Kolom wajib tidak ada: " + strings.Join(kurang.Kolom, "; ") + ". Pakai template resmi dari halaman ini."
	case errors.Is(err, impor.ErrEkstensiTidakDidukung):
		return "Berkas harus .xlsx (template resmi dari halaman ini)."
	case errors.Is(err, impor.ErrBerkasTerlaluBesar):
		return "Berkas lebih dari 5 MB. Bagi menjadi beberapa berkas."
	case errors.Is(err, impor.ErrBukanXLSX):
		return "Berkas bukan Excel .xlsx yang sah."
	case errors.Is(err, impor.ErrTanpaBarisData):
		return "Berkas belum berisi data (mulai isi dari baris 2)."
	case strings.Contains(err.Error(), "judul kolom"):
		return "Judul kolom kosong atau berulang. Pakai template resmi dari halaman ini tanpa mengubah judul kolom."
	}
	return ""
}

// imporPratinjau membaca berkas unggahan dan menampilkan dry-run tanpa menyimpan apa pun.
func (h *Handler) imporPratinjau(w http.ResponseWriter, r *http.Request) {
	d, sess := h.konteks(r, "Pratinjau impor · e-Posyandu")
	if !d.Ada {
		http.Redirect(w, r, "/rme/posyandu", http.StatusSeeOther)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, impor.BatasUkuranBerkas+(64<<10))
	if err := r.ParseMultipartForm(1 << 20); err != nil { // #nosec G120 -- badan dibatasi MaxBytesReader (5 MB + 64 KB) di atas
		h.imporGalat(w, r, "Berkas lebih dari 5 MB atau tidak terbaca.")
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }() // berkas sementara unggahan dihapus
	k, ok := h.s.M.KelompokByKode(r.FormValue("kelompok"))
	if !ok {
		h.imporGalat(w, r, "Pilih kelompok sasaran sesuai template.")
		return
	}
	berkas, hdr, err := r.FormFile("berkas")
	if err != nil {
		h.imporGalat(w, r, "Pilih berkas Excel (.xlsx) lebih dulu.")
		return
	}
	defer func() { _ = berkas.Close() }()

	siap := map[int]barisSiap{}
	nama := map[int]string{}
	dalamBerkas := map[string]int{}
	_, wajib := h.s.M.KolomTemplat(k.Kode)
	hariIni := awalHari(d.Now)
	validasi := func(b impor.Baris) []impor.PesanSel {
		var out []impor.PesanSel
		galat := func(kolom, pesan string) {
			if _, ada := b.Sel[kolom]; !ada {
				kolom = KolomSasaran
			}
			out = append(out, impor.PesanSel{Kolom: kolom, Tingkat: impor.TingkatGalat, Pesan: pesan})
		}
		var p loket.Pasien
		ditemukan := false
		if q := strings.TrimSpace(b.Sel[KolomSasaran]); q != "" {
			hasil, _ := h.lk.Cari(loket.Query{Q: q})
			for _, x := range hasil {
				if h.diWilayah(d.Unit, x) {
					p, ditemukan = x, true
					break
				}
			}
		}
		if !ditemukan {
			galat(KolomSasaran, "Sasaran tidak ditemukan di wilayah kerja Puskesmas. Daftarkan dulu lewat Sasaran baru.")
			return out
		}
		nama[b.Nomor] = p.Nama
		tgl, ok := BacaTanggal(b.Sel[KolomTanggal])
		switch {
		case !ok:
			galat(KolomTanggal, "Tanggal harus DD/MM/YYYY, mis. 14/12/2026.")
			return out
		case tgl.After(hariIni):
			galat(KolomTanggal, "Tanggal kegiatan tidak boleh setelah hari ini.")
			return out
		case tgl.Before(hariIni.Add(-MaksMundurImpor)):
			galat(KolomTanggal, "Kegiatan lebih dari 92 hari lalu; serahkan ke nakes Puskesmas.")
			return out
		}
		iso := tgl.Format("2006-01-02")
		// Validitas (Juknis Peningkatan Kualitas Data Pusdatin): tanggal pengukuran tidak mendahului tanggal lahir.
		if !p.TglLahir.IsZero() && tgl.Before(time.Date(p.TglLahir.Year(), p.TglLahir.Month(), p.TglLahir.Day(), 0, 0, 0, 0, loket.WIB)) {
			galat(KolomTanggal, "Tanggal kegiatan sebelum tanggal lahir sasaran.")
			return out
		}
		bulan := rajal.UmurBulan(p, tgl)
		if bulan < 0 || !k.Cocok(bulan, p.JK) {
			galat(KolomSasaran, "Sasaran tidak termasuk kelompok "+k.Nama+" pada tanggal kegiatan.")
			return out
		}
		if n, ada := dalamBerkas[p.ID+"|"+iso]; ada {
			galat(KolomTanggal, fmt.Sprintf("Sasaran dan tanggal yang sama sudah ada di baris %d berkas ini.", n))
			return out
		}
		dalamBerkas[p.ID+"|"+iso] = b.Nomor
		f := map[string]string{}
		for _, x := range h.s.M.Isian[k.Kode] {
			f[x.Kode] = b.Sel[KolomIsian(x)]
		}
		bersih, errs := h.s.M.Validasi(k.Kode, p.JK, f)
		for _, x := range h.s.M.IsianUntuk(k.Kode, p.JK) {
			if e := errs[x.Kode]; e != "" {
				galat(KolomIsian(x), e)
			}
		}
		if len(out) > 0 {
			return out
		}
		if ditulis := strings.TrimSpace(b.Sel[KolomNama]); ditulis != "" && !strings.EqualFold(ditulis, p.Nama) {
			out = append(out, impor.PesanSel{Kolom: KolomNama, Tingkat: impor.TingkatPeringatan,
				Pesan: "Nama di berkas berbeda dengan data Puskesmas (" + p.Nama + "). Periksa NIK/No. RM."})
		}
		if p.Desa != d.Desa.Nama {
			out = append(out, impor.PesanSel{Kolom: KolomSasaran, Tingkat: impor.TingkatPeringatan, Pesan: "Sasaran tinggal di desa lain (" + p.Desa + ")."})
		}
		waktu := time.Date(tgl.Year(), tgl.Month(), tgl.Day(), 9, 0, 0, 0, loket.WIB)
		if waktu.After(d.Now) {
			waktu = d.Now
		}
		siap[b.Nomor] = barisSiap{PasienID: p.ID, JK: p.JK, Tanggal: iso, Bulan: bulan, Waktu: waktu, Isian: bersih}
		return out
	}
	ekstrak := func(b impor.Baris) impor.KunciDuplikat {
		x := siap[b.Nomor]
		return impor.KunciDuplikat{PatientID: x.PasienID, Tanggal: x.Tanggal, FacilityID: d.Unit.ID, ActivityType: "posyandu-" + k.Kode}
	}
	hasil, err := impor.Pratinjau(r.Context(), berkas, hdr.Filename, impor.Opsi{
		Templat: impor.Templat{KolomWajib: wajib}, ValidasiBaris: validasi, EkstrakKunci: ekstrak,
		PencariDuplikat: pencariDuplikat{h.s}, KolomDuplikat: KolomTanggal,
		Pencatat: pencatatImpor{s: h.s, oleh: sess.Pelaku(d.Unit.ID), kelompok: k.Kode, pos: d.Pos.ID},
	})
	if err != nil {
		pesan := pesanImpor(err)
		if pesan == "" {
			log.Printf("pratinjau impor Posyandu: %v", err)
			pesan = "Berkas belum dapat dibaca karena gangguan. Coba lagi."
		}
		h.imporGalat(w, r, pesan)
		return
	}
	sesi := &sesiImpor{UserID: sess.UserID, Unit: d.Unit.ID, Pos: d.Pos.ID, Kelompok: k.Kode, Berkas: hasil.NamaBerkas, Baris: map[int]barisSiap{}, Dibuat: d.Now}
	for _, b := range hasil.Baris {
		bp := BarisPratinjau{Nomor: b.Nomor, Nama: nama[b.Nomor], Tanggal: b.Sel[KolomTanggal], Status: string(b.Status)}
		for _, p := range b.PesanPerSel {
			bp.Pesan = append(bp.Pesan, p.Pesan)
		}
		if b.BolehDiimpor {
			if x, ok := siap[b.Nomor]; ok {
				sesi.Baris[b.Nomor] = x
			}
		}
		d.Pratinjau = append(d.Pratinjau, bp)
	}
	d.ImpKelompok, d.NamaBerkas = k, hasil.NamaBerkas
	d.JmlHijau, d.JmlKuning, d.JmlMerah, d.JmlSiap = hasil.JumlahHijau, hasil.JumlahKuning, hasil.JumlahMerah, len(sesi.Baris)
	if len(sesi.Baris) > 0 {
		token, err := idMutasi()
		if err != nil {
			log.Printf("pratinjau impor Posyandu: %v", err)
			h.imporGalat(w, r, "Berkas belum dapat dibaca karena gangguan. Coba lagi.")
			return
		}
		h.impMu.Lock()
		if h.imp == nil {
			h.imp = map[string]*sesiImpor{}
		}
		for t, x := range h.imp {
			if d.Now.Sub(x.Dibuat) > masaPratinjau {
				delete(h.imp, t)
			}
		}
		h.imp[token] = sesi
		h.impMu.Unlock()
		d.Token = token
	}
	h.render(w, http.StatusOK, "posyandu_impor", d)
}

// imporSimpan menyimpan baris hijau dan kuning dari pratinjau. Setiap baris memakai client_mutation_id tetap
// (MutasiImpor), sehingga berkas yang sama diimpor dua kali tidak menggandakan catatan.
func (h *Handler) imporSimpan(w http.ResponseWriter, r *http.Request) {
	d, sess := h.konteks(r, "e-Posyandu")
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil || !d.Ada {
		http.Redirect(w, r, "/rme/posyandu", http.StatusSeeOther)
		return
	}
	token := r.PostFormValue("token")
	h.impMu.Lock()
	sesi, ada := h.imp[token]
	milik := ada && sesi.UserID == sess.UserID && sesi.Unit == d.Unit.ID && sesi.Pos == d.Pos.ID
	kadaluwarsa := ada && d.Now.Sub(sesi.Dibuat) > masaPratinjau
	if milik || kadaluwarsa {
		delete(h.imp, token)
	}
	h.impMu.Unlock()
	if !milik || kadaluwarsa {
		h.imporGalat(w, r, "Pratinjau sudah kedaluwarsa atau sudah disimpan. Unggah ulang berkasnya.")
		return
	}
	nomor := make([]int, 0, len(sesi.Baris))
	for n := range sesi.Baris {
		nomor = append(nomor, n)
	}
	sort.Ints(nomor)
	oleh := sess.Pelaku(d.Unit.ID)
	baru, sudah, gagal, mundur := 0, 0, 0, 0
	for _, n := range nomor {
		x := sesi.Baris[n]
		c := Catatan{MutasiID: MutasiImpor(d.Unit.ID, x.PasienID, sesi.Kelompok, x.Tanggal), Unit: d.Unit.ID, Posyandu: d.Pos.ID,
			PasienID: x.PasienID, Kelompok: sesi.Kelompok, Waktu: x.Waktu, Isian: x.Isian, Oleh: sess.Nama, OlehID: sess.UserID, Sumber: SumberImpor}
		_, b, err := h.s.Simpan(r.Context(), c, x.JK, x.Bulan, oleh)
		switch {
		case err != nil:
			log.Printf("simpan impor Posyandu baris %d: %v", n, err)
			gagal++
		case b:
			baru++
			if awalHari(x.Waktu).Before(awalHari(d.Now)) {
				mundur++
			}
		default:
			sudah++
		}
	}
	if h.s.Audit != nil {
		h.s.Audit(oleh, fmt.Sprintf("IMPORT_EXCEL simpan posyandu %s berkas=%s tersimpan=%d sudah=%d gagal=%d sumber=%s",
			sesi.Kelompok, sesi.Berkas, baru, sudah, gagal, SumberImpor), d.Pos.ID)
		if mundur > 0 {
			h.s.Audit(oleh, fmt.Sprintf("BACKDATE_ENTRY impor posyandu %d baris", mundur), d.Pos.ID)
		}
	}
	if gagal > 0 {
		h.imporGalat(w, r, fmt.Sprintf("%d baris tersimpan, %d baris gagal karena gangguan. Unggah ulang berkas yang sama; baris yang sudah tersimpan dilewati.", baru, gagal))
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/rme/posyandu/impor?ok=%d&sudah=%d", baru, sudah), http.StatusSeeOther)
}
