package apotek

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Status pengajuan LPLPO dua langkah Puskesmas -> GFK (keputusan Zali #3B).
const (
	StatusLPLPODiajukan  = "DIAJUKAN"
	StatusLPLPODisetujui = "DISETUJUI"
)

// Galat pengajuan dan persetujuan LPLPO yang aman ditampilkan.
var (
	ErrLPLPOBulan          = errors.New("periode bulan LPLPO tidak valid")
	ErrLPLPOKosong         = errors.New("tidak ada obat dengan jumlah permintaan lebih dari 0 pada bulan ini")
	ErrLPLPOSudahDisetujui = errors.New("pengajuan LPLPO bulan ini sudah disetujui GFK dan tidak dapat diubah")
	ErrLPLPOBelumDiajukan  = errors.New("pengajuan LPLPO belum dikirim oleh Apoteker Puskesmas")
	ErrLPLPOJumlahSetuju   = errors.New("jumlah disetujui harus bilangan bulat 0 sampai 100.000")
)

// ItemPengajuanLPLPO adalah satu baris obat dalam pengajuan LPLPO (Zero Patient Data).
type ItemPengajuanLPLPO struct {
	KFA       string `json:"kfa"`
	Nama      string `json:"nama"`
	Diminta   int    `json:"diminta"`
	Disetujui int    `json:"disetujui"`
}

// PengajuanLPLPO adalah dokumen pengajuan LPLPO bulanan satu Puskesmas beserta persetujuan GFK.
type PengajuanLPLPO struct {
	Unit          string
	Bulan         string
	Status        string
	CatatanUnit   string
	CatatanGFK    string
	DiajukanOleh  string
	DiajukanAt    time.Time
	DisetujuiOleh string
	DisetujuiAt   time.Time
	Item          []ItemPengajuanLPLPO
}

func (p PengajuanLPLPO) salin() PengajuanLPLPO {
	cp := p
	if p.Item != nil {
		cp.Item = make([]ItemPengajuanLPLPO, len(p.Item))
		copy(cp.Item, p.Item)
	}
	return cp
}

// TotalDiminta menjumlahkan seluruh satuan yang diminta Puskesmas.
func (p PengajuanLPLPO) TotalDiminta() int {
	n := 0
	for _, it := range p.Item {
		n += it.Diminta
	}
	return n
}

// TotalDisetujui menjumlahkan seluruh satuan yang disetujui GFK.
func (p PengajuanLPLPO) TotalDisetujui() int {
	n := 0
	for _, it := range p.Item {
		n += it.Disetujui
	}
	return n
}

func kunciPengajuan(unit, bulan string) string { return unit + "|" + bulan }

func validasiBulanPengajuan(bulan string, now time.Time) (time.Time, error) {
	t, err := time.ParseInLocation("2006-01", strings.TrimSpace(bulan), loket.WIB)
	if err != nil || t.After(now) || !t.After(now.AddDate(-2, 0, 0)) {
		return time.Time{}, ErrLPLPOBulan
	}
	return AwalBulan(t), nil
}

func rapiCatatan(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > 300 {
		s = string([]rune(s)[:300])
	}
	return s
}

// PengajuanLPLPO mengembalikan salinan pengajuan LPLPO satu Puskesmas pada bulan YYYY-MM.
func (s *Store) PengajuanLPLPO(unit, bulan string) (PengajuanLPLPO, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.lplpoPengajuan[kunciPengajuan(unit, bulan)]
	if !ok {
		return PengajuanLPLPO{}, false
	}
	return p.salin(), true
}

// AjukanLPLPO mengirim (atau memperbarui selama masih DIAJUKAN) pengajuan LPLPO bulan berjalan/lalu ke GFK.
func (s *Store) AjukanLPLPO(ctx context.Context, unit, bulan, catatan, olehNama string, oleh audit.Pelaku) (PengajuanLPLPO, error) {
	awal, err := validasiBulanPengajuan(bulan, s.Now())
	if err != nil {
		return PengajuanLPLPO{}, err
	}
	bulanKey := awal.Format("2006-01")
	unitSah := false
	for _, u := range s.rj.Lk.Units {
		if u.ID == unit {
			unitSah = true
			break
		}
	}
	if !unitSah {
		return PengajuanLPLPO{}, ErrSBBKTujuan
	}
	l, err := s.LPLPO(ctx, unit, awal)
	if err != nil {
		return PengajuanLPLPO{}, fmt.Errorf("hitung LPLPO pengajuan: %w", err)
	}
	var item []ItemPengajuanLPLPO
	for _, b := range l.Baris {
		if b.Permintaan > 0 && strings.TrimSpace(b.KFA) != "" {
			item = append(item, ItemPengajuanLPLPO{KFA: b.KFA, Nama: b.Nama, Diminta: b.Permintaan})
		}
	}
	if len(item) == 0 {
		return PengajuanLPLPO{}, ErrLPLPOKosong
	}
	p := PengajuanLPLPO{
		Unit:         unit,
		Bulan:        bulanKey,
		Status:       StatusLPLPODiajukan,
		CatatanUnit:  rapiCatatan(catatan),
		DiajukanOleh: olehNama,
		DiajukanAt:   s.Now().Truncate(time.Microsecond),
		Item:         item,
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lplpoPengajuan == nil {
		s.lplpoPengajuan = map[string]*PengajuanLPLPO{}
	}
	k := kunciPengajuan(unit, bulanKey)
	ada, sudah := s.lplpoPengajuan[k]
	if sudah && ada.Status == StatusLPLPODisetujui {
		return PengajuanLPLPO{}, ErrLPLPOSudahDisetujui
	}
	revisi := sudah && ada.Status == StatusLPLPODiajukan
	if s.simpan != nil {
		if err := s.simpan.SimpanPengajuanLPLPO(ctx, p.salin()); err != nil {
			return PengajuanLPLPO{}, fmt.Errorf("simpan pengajuan LPLPO: %w", err)
		}
	}
	cp := p.salin()
	s.lplpoPengajuan[k] = &cp
	aksi := "CREATE pengajuan LPLPO"
	if revisi {
		aksi = "UPDATE pengajuan LPLPO"
	}
	s.rj.Lk.Catat(oleh, aksi, unit+" "+bulanKey)
	return cp.salin(), nil
}

// SetujuiLPLPO menyetujui pengajuan LPLPO yang berstatus DIAJUKAN. Jumlah per KFA yang tidak ada pada map disetujui
// otomatis memakai jumlah Diminta.
func (s *Store) SetujuiLPLPO(ctx context.Context, unit, bulan string, disetujui map[string]int, catatan, olehNama string, oleh audit.Pelaku) (PengajuanLPLPO, error) {
	awal, err := validasiBulanPengajuan(bulan, s.Now())
	if err != nil {
		return PengajuanLPLPO{}, err
	}
	bulanKey := awal.Format("2006-01")
	for _, n := range disetujui {
		if n < 0 || n > 100_000 {
			return PengajuanLPLPO{}, ErrLPLPOJumlahSetuju
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	k := kunciPengajuan(unit, bulanKey)
	ada, ok := s.lplpoPengajuan[k]
	if !ok {
		return PengajuanLPLPO{}, ErrLPLPOBelumDiajukan
	}
	if ada.Status == StatusLPLPODisetujui {
		return PengajuanLPLPO{}, ErrLPLPOSudahDisetujui
	}
	baru := ada.salin()
	for i := range baru.Item {
		if n, dipilih := disetujui[baru.Item[i].KFA]; dipilih {
			baru.Item[i].Disetujui = n
		} else {
			baru.Item[i].Disetujui = baru.Item[i].Diminta
		}
	}
	baru.Status = StatusLPLPODisetujui
	baru.CatatanGFK = rapiCatatan(catatan)
	baru.DisetujuiOleh = olehNama
	baru.DisetujuiAt = s.Now().Truncate(time.Microsecond)

	if s.simpan != nil {
		if err := s.simpan.SetujuiPengajuanLPLPO(ctx, baru.salin()); err != nil {
			return PengajuanLPLPO{}, fmt.Errorf("setujui pengajuan LPLPO: %w", err)
		}
	}
	cp := baru.salin()
	s.lplpoPengajuan[k] = &cp
	s.rj.Lk.Catat(oleh, "APPROVE pengajuan LPLPO", unit+" "+bulanKey)
	return cp.salin(), nil
}

// SimpanPengajuanLPLPO menyimpan pengajuan LPLPO ke PostgreSQL selama statusnya belum DISETUJUI.
func (pg *Postgres) SimpanPengajuanLPLPO(ctx context.Context, p PengajuanLPLPO) error {
	isi, err := json.Marshal(p.Item)
	if err != nil {
		return fmt.Errorf("kodekan item pengajuan LPLPO: %w", err)
	}
	n, err := kueri.New(pg.Pool).SimpanPengajuanLPLPO(ctx, kueri.SimpanPengajuanLPLPOParams{
		FacilityID:   p.Unit,
		Bulan:        p.Bulan,
		Item:         isi,
		CatatanUnit:  p.CatatanUnit,
		DiajukanOleh: p.DiajukanOleh,
		DiajukanAt:   p.DiajukanAt,
	})
	if err != nil {
		return fmt.Errorf("simpan pengajuan LPLPO: %w", err)
	}
	if n == 0 {
		return ErrLPLPOSudahDisetujui
	}
	return nil
}

// SetujuiPengajuanLPLPO menyetujui pengajuan LPLPO berstatus DIAJUKAN di PostgreSQL.
func (pg *Postgres) SetujuiPengajuanLPLPO(ctx context.Context, p PengajuanLPLPO) error {
	isi, err := json.Marshal(p.Item)
	if err != nil {
		return fmt.Errorf("kodekan item persetujuan LPLPO: %w", err)
	}
	at := p.DisetujuiAt
	n, err := kueri.New(pg.Pool).SetujuiPengajuanLPLPO(ctx, kueri.SetujuiPengajuanLPLPOParams{
		Item:          isi,
		CatatanGfk:    p.CatatanGFK,
		DisetujuiOleh: p.DisetujuiOleh,
		DisetujuiAt:   &at,
		FacilityID:    p.Unit,
		Bulan:         p.Bulan,
	})
	if err != nil {
		return fmt.Errorf("setujui pengajuan LPLPO: %w", err)
	}
	if n == 0 {
		return ErrLPLPOSudahDisetujui
	}
	return nil
}

// MuatPengajuanLPLPO memuat seluruh pengajuan LPLPO sejak waktu tertentu.
func (pg *Postgres) MuatPengajuanLPLPO(ctx context.Context, sejak time.Time) ([]PengajuanLPLPO, error) {
	rows, err := kueri.New(pg.Pool).PengajuanLPLPOSejak(ctx, sejak)
	if err != nil {
		return nil, fmt.Errorf("muat pengajuan LPLPO: %w", err)
	}
	out := make([]PengajuanLPLPO, 0, len(rows))
	for _, r := range rows {
		var item []ItemPengajuanLPLPO
		if err := json.Unmarshal(r.Item, &item); err != nil {
			return nil, fmt.Errorf("baca item pengajuan LPLPO %s %s: %w", r.FacilityID, r.Bulan, err)
		}
		var disetujuiAt time.Time
		if r.DisetujuiAt != nil {
			disetujuiAt = *r.DisetujuiAt
		}
		out = append(out, PengajuanLPLPO{
			Unit:          r.FacilityID,
			Bulan:         r.Bulan,
			Status:        r.Status,
			CatatanUnit:   r.CatatanUnit,
			CatatanGFK:    r.CatatanGfk,
			DiajukanOleh:  r.DiajukanOleh,
			DiajukanAt:    r.DiajukanAt,
			DisetujuiOleh: r.DisetujuiOleh,
			DisetujuiAt:   disetujuiAt,
			Item:          item,
		})
	}
	return out, nil
}
