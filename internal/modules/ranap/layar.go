package ranap

import (
	"fmt"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

// Bagian lipat dan isian otomatis layar rawat inap (PRD 4.C, permintaan Puskesmas: tidak perlu menggulir jauh).

// Stat adalah penanda kelengkapan satu bagian (kelas CSS ok, wait, netral).
type Stat struct{ Kelas, Teks string }

// BagianLayar adalah satu bagian lipat pada tab aktif.
type BagianLayar struct {
	ID, Nama string
	Stat     Stat
}

var labelFisik = []struct{ kode, label string }{
	{"f_kepala", "Kepala"}, {"f_mata", "Mata"}, {"f_tht", "THT"}, {"f_leher", "Leher"}, {"f_dada", "Dada"},
	{"f_perut", "Perut"}, {"f_ekstremitas", "Ekstremitas"}, {"f_kulit", "Kulit"},
}

func gabung(bagian []string) string {
	var out []string
	for _, b := range bagian {
		if strings.TrimSpace(b) != "" {
			out = append(out, strings.TrimSpace(b))
		}
	}
	return strings.Join(out, "; ")
}

func teksDx(dx []rajal.Dx) string {
	var out []string
	for _, d := range dx {
		out = append(out, strings.TrimSpace(d.Kode+" "+d.Display))
	}
	return strings.Join(out, "; ")
}

// nilaiSumber membaca satu sumber isian awal asesmen.
func nilaiSumber(src string, e rajal.Encounter, t *Triase, r Rawat) string {
	jenis, kolom, _ := strings.Cut(src, ":")
	switch jenis {
	case "rj":
		switch kolom {
		case "alergi":
			j := e.Fields["alergi_jenis"]
			if j == "" || j == "Tidak ada" {
				return j
			}
			return gabung([]string{j, e.Fields["alergi_ket"]})
		case "fisik":
			var b []string
			for _, f := range labelFisik {
				if v := strings.TrimSpace(e.Fields[f.kode]); v != "" {
					b = append(b, f.label+": "+v)
				}
			}
			return strings.Join(b, "; ")
		case "edukasi":
			return strings.Join(e.Multi["edukasi"], "; ")
		}
		return strings.TrimSpace(e.Fields[kolom])
	case "triase":
		if t == nil {
			return ""
		}
		switch kolom {
		case "keluhan":
			return t.Keluhan
		case "abcde":
			var b []string
			for _, k := range []string{"a", "b", "c", "d", "e"} {
				if v := t.ABCDE(k); v != "" {
					b = append(b, strings.ToUpper(k)+": "+v)
				}
			}
			return strings.Join(b, "; ")
		}
		return t.ABCDE(kolom)
	case "dx":
		return teksDx(r.DxMasuk)
	}
	return ""
}

// saranAsesmen mengisi awal asesmen yang masih kosong dari pemeriksaan UGD/Poli asal, triase, dan diagnosis masuk.
func (s *Store) saranAsesmen(r Rawat) map[string]string {
	e := s.Rj.Get(r.AsalVID)
	var t *Triase
	if c, ok := s.CatatanTriase(r.AsalVID); ok {
		t = c.Terakhir()
	}
	out := map[string]string{}
	for _, b := range s.M.Asesmen {
		for _, f := range b.Field {
			if f.Sumber == "" || r.Asesmen[f.Kode] != "" {
				continue
			}
			for _, src := range strings.Split(f.Sumber, "|") {
				if v := nilaiSumber(src, e, t, r); v != "" {
					out[f.Kode] = potong(v, maksTeks)
					break
				}
			}
		}
	}
	return out
}

// TeksTTV meringkas satu observasi untuk CPPT, serah terima, dan resume.
func TeksTTV(o Observasi) string {
	return fmt.Sprintf("TD %d/%d mmHg, nadi %d x/menit, RR %d x/menit, suhu %s °C, SpO₂ %d%%, EWS %d (%s)",
		o.Sistolik, o.Diastolik, o.Nadi, o.RR, o.SuhuTeks(), o.SpO2, o.EWS.Total, o.EWS.Zona)
}

// otomatis menyusun isian dari catatan pasien per kolom formulir (tombol "dari catatan").
func (s *Store) otomatis(r Rawat, hari int) map[string][]Frasa {
	out := map[string][]Frasa{}
	tambah := func(k, label, teks string) {
		if strings.TrimSpace(teks) != "" {
			out[k] = append(out[k], Frasa{Label: label, Teks: potong(teks, maksTeks)})
		}
	}
	ttv := ""
	if o, ok := r.ObsTerakhir(); ok {
		ttv = TeksTTV(o)
	}
	dx := teksDx(r.DxMasuk)
	var obat, aktif []string
	for _, o := range r.Obat {
		obat = append(obat, o.Nama+" "+o.Dosis)
		if !o.Henti {
			aktif = append(aktif, o.Nama+" "+o.Dosis+" "+o.Frekuensi)
		}
	}
	var risiko []string
	for _, k := range UrutInstrumen {
		if p, ok := r.PenilaianTerakhir(k); ok && p.Alert {
			risiko = append(risiko, p.Kategori)
		}
	}
	tambah("cppt_o", "TTV terakhir", ttv)
	tambah("cppt_a", "Diagnosis masuk", dx)
	tambah("pulang_kondisi", "TTV terakhir", ttv)
	tambah("serah_s", "Ringkasan", fmt.Sprintf("Pasien hari rawat ke-%d di tempat tidur %s, DPJP %s", hari, r.Bed, r.DPJP))
	tambah("serah_b", "Indikasi dan diagnosis", gabung([]string{r.Indikasi, dx}))
	tambah("serah_a", "TTV dan risiko", gabung([]string{ttv, strings.Join(risiko, ", ")}))
	if n := r.InstruksiTertunda(); n > 0 {
		tambah("serah_r", "Instruksi tertunda", fmt.Sprintf("%d instruksi lisan menunggu verifikasi DPJP", n))
	}
	tambah("serah_r", "Obat berjalan", strings.Join(aktif, "; "))
	resume := []string{fmt.Sprintf("Dirawat %d hari atas indikasi %s", hari, r.Indikasi)}
	if dx != "" {
		resume = append(resume, "Diagnosis masuk: "+dx)
	}
	if len(obat) > 0 {
		resume = append(resume, "Obat yang diberikan: "+strings.Join(obat, ", "))
	}
	if t := r.Asesmen["tindakan"]; t != "" {
		resume = append(resume, "Tindakan: "+t)
	}
	if ttv != "" {
		resume = append(resume, "Observasi terakhir: "+ttv)
	}
	tambah("pulang_resume", "Susun dari catatan", strings.Join(resume, ". ")+".")
	return out
}

func statIsi(n, total int) Stat {
	switch {
	case total == 0:
		return Stat{"netral", "—"}
	case n == total:
		return Stat{"ok", "Lengkap"}
	case n == 0:
		return Stat{"wait", "Belum diisi"}
	}
	return Stat{"wait", fmt.Sprintf("%d/%d terisi", n, total)}
}

func statAda(ada bool, ok, belum string) Stat {
	if ada {
		return Stat{"ok", ok}
	}
	return Stat{"wait", belum}
}

func statOpsional(n int, satuan string) Stat {
	if n == 0 {
		return Stat{"netral", "Bila perlu"}
	}
	return Stat{"ok", fmt.Sprintf("%d %s", n, satuan)}
}

// BagianTab menyusun bagian lipat tab aktif beserta penanda kelengkapannya.
func (s *Store) BagianTab(r Rawat, tab string) []BagianLayar {
	var out []BagianLayar
	add := func(id, nama string, st Stat) { out = append(out, BagianLayar{ID: id, Nama: nama, Stat: st}) }
	switch tab {
	case "masuk":
		add("spr", "Surat Perintah Rawat", Stat{"ok", "Terisi"})
		add("setuju", "Persetujuan dan 3P", statAda(r.Persetujuan != nil, "Disetujui", "Belum"))
		add("nyata", "Pernyataan", statOpsional(len(r.Pernyataan), "pernyataan"))
		add("serah", "Serah terima", statOpsional(len(r.SerahTerima), "kali"))
	case "asesmen":
		for _, b := range s.M.Asesmen {
			n := 0
			for _, f := range b.Field {
				if r.Asesmen[f.Kode] != "" {
					n++
				}
			}
			add("as-"+b.Kode, b.Label, statIsi(n, len(b.Field)))
		}
		for _, k := range UrutInstrumen {
			p, ok := r.PenilaianTerakhir(k)
			st := Stat{"wait", "Belum dinilai"}
			if ok {
				st = Stat{"ok", fmt.Sprintf("Skor %d · %s", p.Total, p.Kategori)}
			}
			add("nilai-"+k, s.M.Skala.Label(k), st)
		}
	case "observasi":
		add("obs-isi", "Catat observasi", statOpsional(len(r.Observasi), "observasi"))
		add("obs-riwayat", "Lembar observasi", statOpsional(len(r.Observasi), "baris"))
	case "cppt":
		st := statOpsional(len(r.CPPT), "catatan")
		if n := r.InstruksiTertunda(); n > 0 {
			st = Stat{"wait", fmt.Sprintf("%d instruksi belum diverifikasi", n)}
		}
		add("cppt-isi", "Tulis CPPT", st)
		add("cppt-riwayat", "Riwayat CPPT", statOpsional(len(r.CPPT), "catatan"))
		add("mar", "Pemberian obat (MAR)", statOpsional(len(r.Obat), "obat"))
	case "pulang":
		add("resume", "Resume pulang", statAda(r.Pulang != nil, "Dipulangkan", "Belum"))
	case "persalinan":
		p := r.Persalinan
		if p == nil {
			p = &Persalinan{}
		}
		isiBagian := func(b BagianIsian) Stat {
			n := 0
			for _, f := range b.Field {
				if p.Isian[f.Kode] != "" {
					n++
				}
			}
			return statIsi(n, len(b.Field))
		}
		for i, b := range s.M.Catatan {
			add("ps-"+b.Kode, b.Label, isiBagian(b))
			if i == 0 {
				g := s.M.GrafikPartograf(p)
				st := statOpsional(len(p.Partograf), "pemeriksaan")
				if g.Lewat != "" {
					st = Stat{"warn", "Melewati garis " + strings.ToLower(g.Lewat)}
				}
				add("ps-partograf", "Partograf", st)
			}
		}
		add("ps-kala4", "Pemantauan kala IV", statIsi(min(len(p.KalaIV), 6), 6))
		add("ps-bayi", "Bayi baru lahir", statAda(len(p.Bayi) > 0, fmt.Sprintf("%d bayi", len(p.Bayi)), "Belum"))
		add("ps-nifas", "Kunjungan nifas", statOpsional(len(p.Nifas), "kunjungan"))
		n, total := 0, 0
		for _, x := range s.KelengkapanKlaim(r) {
			total++
			if x.Ok {
				n++
			}
		}
		add("ps-klaim", "Kelengkapan berkas", statIsi(n, total))
	}
	return out
}

// LanjutBagian memetakan ID bagian ke bagian sesudahnya (tombol "Lanjut").
func LanjutBagian(b []BagianLayar) map[string]BagianLayar {
	out := map[string]BagianLayar{}
	for i := 0; i+1 < len(b); i++ {
		out[b[i].ID] = b[i+1]
	}
	return out
}

// StatBagian memetakan ID bagian ke penanda untuk template.
func StatBagian(b []BagianLayar) map[string]Stat {
	out := map[string]Stat{}
	for _, x := range b {
		out[x.ID] = x.Stat
	}
	return out
}
