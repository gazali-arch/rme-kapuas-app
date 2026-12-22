package ranap

import (
	"context"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// SimpanBayiIsianMentah menulis satu isian bayi tanpa validasi, untuk menyiapkan data lama dalam tes.
func (s *Store) SimpanBayiIsianMentah(ctx context.Context, id, unit string, idx int, kode, nilai string) error {
	return s.editPersalinan(ctx, id, unit, audit.Sebagai("tes"), "TES isian mentah", func(_ *Rawat, p *Persalinan, _ time.Time) error {
		b, err := bayiKe(p, idx)
		if err != nil {
			return err
		}
		if b.Isian == nil {
			b.Isian = map[string]string{}
		}
		b.Isian[kode] = nilai
		return nil
	})
}
