package audit

import (
	"context"
	"fmt"
	"time"
)

// BatasCatatKeras adalah waktu maksimum menunggu penulisan jejak pada CatatKeras.
const BatasCatatKeras = 3 * time.Second

// PesanGagalKeras adalah pesan 500 untuk permintaan yang dibatalkan karena jejak tidak tertulis.
const PesanGagalKeras = "Jejak aktivitas tidak dapat dicatat, jadi permintaan dibatalkan. Coba lagi."

// CatatKeras menulis satu entri jejak dan mengembalikan galatnya, berbeda dengan pencatatan biasa yang hanya
// mencatat log. Dipakai oleh ekspor dan pembacaan data per orang: bila galat, pemanggil wajib berhenti sebelum
// mengirim data apa pun (gagal-tertutup). p nil dianggap galat.
func CatatKeras(ctx context.Context, p Pencatat, oleh Pelaku, aksi, target string, now time.Time) error {
	if p == nil {
		return fmt.Errorf("pencatat jejak belum disiapkan")
	}
	e := Baru(oleh, aksi, target)
	e.Waktu = now
	ctx, cancel := context.WithTimeout(ctx, BatasCatatKeras)
	defer cancel()
	if err := p.Catat(ctx, e); err != nil {
		return fmt.Errorf("catat jejak %q: %w", aksi, err)
	}
	return nil
}
