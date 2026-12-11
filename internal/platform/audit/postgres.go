package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Postgres menulis jejak ke tabel audit_logs (berpartisi bulanan; trigger menolak UPDATE dan DELETE).
type Postgres struct {
	Pool *pgxpool.Pool
}

// reUUID memeriksa bentuk UUID; akun contoh di memori memakai ID bukan UUID dan disimpan tanpa user_id.
var reUUID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func kosongNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Catat menyisipkan satu baris. Hanya INSERT: tabel menolak perubahan dan penghapusan.
func (p *Postgres) Catat(ctx context.Context, e Entri) error {
	if e.Waktu.IsZero() {
		e.Waktu = time.Now()
	}
	var uid *string
	if reUUID.MatchString(e.UserID) {
		uid = &e.UserID
	}
	detail, err := json.Marshal(map[string]string{"username": e.Username})
	if err != nil {
		return fmt.Errorf("catat audit: %w", err)
	}
	err = kueri.New(p.Pool).CatatAudit(ctx, kueri.CatatAuditParams{
		OccurredAt: e.Waktu, UserID: uid, FacilityID: kosongNil(e.FacilityID), ActiveRole: &e.Peran,
		Action: e.Aksi, Target: &e.Target, Detail: detail,
	})
	if err != nil {
		return fmt.Errorf("catat audit: %w", err)
	}
	return nil
}

// Terbaru membaca n baris terakhir satu Puskesmas dalam 90 hari terakhir (filter tanggal untuk partition pruning).
func (p *Postgres) Terbaru(ctx context.Context, facilityID string, n int) ([]Entri, error) {
	if n < 0 || n > 1000 {
		n = 1000
	}
	rows, err := kueri.New(p.Pool).AuditTerbaru(ctx, kueri.AuditTerbaruParams{FacilityID: &facilityID, Batas: int32(n)}) //nolint:gosec // n dibatasi 0..1000
	if err != nil {
		return nil, fmt.Errorf("baca audit: %w", err)
	}
	out := make([]Entri, 0, len(rows))
	for _, r := range rows {
		out = append(out, Entri{Waktu: r.OccurredAt, UserID: r.UserID, Username: r.Username, FacilityID: r.FacilityID,
			Peran: r.ActiveRole, Aksi: r.Action, Target: r.Target})
	}
	return out, nil
}
