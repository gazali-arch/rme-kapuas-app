// Package notifikasi menyusun pemberitahuan di lonceng header untuk peran aktif dan mengirim pembaruannya lewat
// Server-Sent Events (AGENTS 8B.D: badge notifikasi real-time). Isi hanya jumlah dan tautan ke daftar kerja, tanpa
// nama atau data pasien (lonceng dapat terlihat orang lain di layar).
package notifikasi

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sort"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// Jalur pemberitahuan. Middleware auth tidak memperpanjang sesi untuk jalur ini (AGENTS 3.7: batas diam 30 menit
// tidak boleh tertunda hanya karena lonceng memperbarui diri).
const (
	Jalur    = auth.JalurNotifikasi
	JalurSSE = auth.JalurNotifikasi + "/sse"
)

// Butir adalah satu pemberitahuan: jumlah pekerjaan yang menunggu dan tautan ke daftarnya.
type Butir struct {
	Teks    string `json:"teks"`
	Href    string `json:"href"`
	Jumlah  int    `json:"jumlah"`
	Penting bool   `json:"penting,omitempty"` // mis. nilai kritis, pasien UGD belum ditriase, kiriman gagal
}

// Ringkasan adalah isi lonceng.
type Ringkasan struct {
	Total int     `json:"total"`
	Butir []Butir `json:"butir"`
}

// Sumber menghasilkan pemberitahuan untuk sesi pada Puskesmas unitID. Sumber memeriksa izin peran aktif sendiri dan
// mengembalikan nil bila tidak relevan.
type Sumber func(ctx context.Context, sess auth.Session, unitID string) []Butir

// Layanan mengumpulkan pemberitahuan dari semua sumber.
type Layanan struct {
	sumber []Sumber
	// Selang adalah jeda pemeriksaan ulang pada aliran SSE; Umur adalah lama satu aliran sebelum ditutup (peramban
	// menyambung ulang sendiri).
	Selang, Umur time.Duration
}

// Baru membuat Layanan.
func Baru() *Layanan { return &Layanan{Selang: 15 * time.Second, Umur: 5 * time.Minute} }

// Tambah mendaftarkan satu sumber pemberitahuan.
func (l *Layanan) Tambah(s Sumber) { l.sumber = append(l.sumber, s) }

// Hitung menyusun ringkasan pemberitahuan. Butir berjumlah 0 tidak ditampilkan; yang penting lebih dulu.
func (l *Layanan) Hitung(ctx context.Context, sess auth.Session, unitID string) Ringkasan {
	out := Ringkasan{Butir: []Butir{}}
	for _, s := range l.sumber {
		for _, b := range aman(ctx, s, sess, unitID) {
			if b.Jumlah <= 0 {
				continue
			}
			out.Total += b.Jumlah
			out.Butir = append(out.Butir, b)
		}
	}
	sort.SliceStable(out.Butir, func(i, j int) bool { return out.Butir[i].Penting && !out.Butir[j].Penting })
	return out
}

// aman menjalankan satu sumber; galat tak terduga di satu sumber tidak menjatuhkan server (AGENTS 3.1).
func aman(ctx context.Context, s Sumber, sess auth.Session, unitID string) (out []Butir) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("sumber pemberitahuan: %v", r)
			out = nil
		}
	}()
	return s(ctx, sess, unitID)
}

// Routes mendaftarkan jalur pemberitahuan (di bawah /rme/, wajib masuk).
func (l *Layanan) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+Jalur, l.json)
	mux.HandleFunc("GET "+JalurSSE, l.sse)
}

func (l *Layanan) json(w http.ResponseWriter, r *http.Request) {
	sess, ok := auth.FromContext(r.Context())
	if !ok {
		http.Error(w, "Sesi tidak ditemukan", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(l.Hitung(r.Context(), sess, auth.UnitID(r))); err != nil {
		log.Printf("tulis pemberitahuan: %v", err)
	}
}

// sse mengalirkan ringkasan setiap kali berubah, diperiksa tiap Selang, selama Umur. Sesi diperiksa ulang tiap
// putaran tanpa memperpanjangnya; bila sesi berakhir, aliran ditutup dengan peristiwa "sesi".
func (l *Layanan) sse(w http.ResponseWriter, r *http.Request) {
	sess, ok := auth.FromContext(r.Context())
	if !ok {
		http.Error(w, "Sesi tidak ditemukan", http.StatusUnauthorized)
		return
	}
	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	unit := auth.UnitID(r)
	ctx := r.Context()
	selesai := time.NewTimer(l.Umur)
	defer selesai.Stop()
	tik := time.NewTicker(l.Selang)
	defer tik.Stop()
	terakhir := ""
	kirim := func(peristiwa, data string) bool {
		_ = rc.SetWriteDeadline(time.Now().Add(l.Selang + 10*time.Second))
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", peristiwa, data); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	_, _ = fmt.Fprintf(w, "retry: %d\n\n", (l.Selang * 2).Milliseconds())
	for {
		if cek := auth.CekSesi(r); cek != nil && !cek(sess.ID) {
			kirim("sesi", "{}")
			return
		}
		b, err := json.Marshal(l.Hitung(ctx, sess, unit))
		if err != nil {
			return
		}
		if s := string(b); s != terakhir {
			if !kirim("ringkasan", s) {
				return
			}
			terakhir = s
		} else if !kirim("detak", "{}") {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-selesai.C:
			return
		case <-tik.C:
		}
	}
}
