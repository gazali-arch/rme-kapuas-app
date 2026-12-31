package loket

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Penyimpan menyimpan pasien dan kunjungan secara permanen (mis. PostgreSQL). Store tetap memegang salinan di memori
// untuk dibaca layar; setiap perubahan ditulis ke Penyimpan lebih dulu, dan baru diterapkan bila penulisan berhasil.
type Penyimpan interface {
	SimpanPasien(ctx context.Context, p Pasien) error
	SimpanKunjungan(ctx context.Context, k Kunjungan, unitID string) error
	// Muat membaca seluruh pasien dan kunjungan sejak waktu tertentu (filter tanggal untuk partition pruning).
	Muat(ctx context.Context, sejak time.Time) ([]Pasien, []KunjunganUnit, error)
}

// SumberTarif dipenuhi penyimpan yang juga menyimpan master tarif berversi (opsional).
type SumberTarif interface {
	TarifBerlaku(ctx context.Context, tgl time.Time) ([]Tarif, error)
}

// KunjunganUnit adalah kunjungan beserta ID Puskesmasnya.
type KunjunganUnit struct {
	Kunjungan
	UnitID string
}

// JendelaMuat adalah rentang kunjungan lama yang dimuat ke memori saat server mulai.
const JendelaMuat = 90 * 24 * time.Hour

func ctxSimpan() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

func (s *Store) simpanPasien(p Pasien) error {
	if s.simpan == nil {
		return nil
	}
	ctx, cancel := ctxSimpan()
	defer cancel()
	if err := s.simpan.SimpanPasien(ctx, p); err != nil {
		return fmt.Errorf("data pasien belum tersimpan, coba lagi: %w", err)
	}
	return nil
}

func (s *Store) simpanKunjungan(k Kunjungan) error {
	if s.simpan == nil {
		return nil
	}
	ctx, cancel := ctxSimpan()
	defer cancel()
	if err := s.simpan.SimpanKunjungan(ctx, k, s.unitOf[k.ID]); err != nil {
		return fmt.Errorf("data kunjungan belum tersimpan, coba lagi: %w", err)
	}
	return nil
}

// salin membuat salinan kunjungan termasuk rincian, agar perubahan bisa dibatalkan bila penyimpanan gagal.
func salin(k *Kunjungan) Kunjungan {
	cp := *k
	cp.Bayar.Items = append([]Item(nil), k.Bayar.Items...)
	cp.Bayar.Batal = append([]KuitansiBatal(nil), k.Bayar.Batal...)
	for i := range cp.Bayar.Batal {
		cp.Bayar.Batal[i].Items = append([]Item(nil), k.Bayar.Batal[i].Items...)
	}
	if k.Bayar.Setoran != nil {
		st := *k.Bayar.Setoran
		cp.Bayar.Setoran = &st
	}
	return cp
}

// PakaiPenyimpan menyambungkan Store ke penyimpan permanen. Bila penyimpan masih kosong dan isiContoh true, data
// contoh yang sudah ada di memori disalin ke penyimpan (lingkungan uji). Bila tidak kosong, isi memori diganti dengan
// isi penyimpan. Bila kosong dan isiContoh false, memori dikosongkan (produksi tidak memakai data contoh).
func (s *Store) PakaiPenyimpan(ctx context.Context, p Penyimpan, isiContoh bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := p.(SumberTarif); ok {
		tarif, err := st.TarifBerlaku(ctx, s.Now())
		if err != nil {
			return fmt.Errorf("muat tarif: %w", err)
		}
		if len(tarif) == 0 {
			return fmt.Errorf("muat tarif: tidak ada tarif yang berlaku pada %s", s.Now().Format("2006-01-02"))
		}
		if err := periksaSensitif(s.sensitif, tarif); err != nil {
			return fmt.Errorf("muat tarif: %w", err)
		}
		s.Tarif = tarif
	}
	pas, kun, err := p.Muat(ctx, s.Now().Add(-JendelaMuat))
	if err != nil {
		return fmt.Errorf("muat pasien dan kunjungan: %w", err)
	}
	if len(pas) == 0 && isiContoh {
		for _, x := range s.urutPasien() {
			if err := p.SimpanPasien(ctx, *x); err != nil {
				return fmt.Errorf("salin pasien contoh: %w", err)
			}
		}
		for _, id := range s.urutan {
			if err := p.SimpanKunjungan(ctx, *s.kunjungan[id], s.unitOf[id]); err != nil {
				return fmt.Errorf("salin kunjungan contoh: %w", err)
			}
		}
		s.simpan = p
		return nil
	}
	s.pasien, s.kunjungan, s.unitOf, s.urutan = make(map[string]*Pasien, len(pas)), map[string]*Kunjungan{}, map[string]string{}, nil
	s.seqPas, s.seqKun, s.seqNomor, s.seqKw = 0, 0, map[string]int{}, map[string]int{}
	for i := range pas {
		x := pas[i]
		s.pasien[x.ID] = &x
		s.seqPas = max(s.seqPas, angkaAkhir(x.ID))
	}
	s.bangunIndeksPasien() // indeks pencarian diturunkan sekali dari peta pasien yang baru (append, lalu urutkan sekali)
	for i := range kun {
		k := kun[i].Kunjungan
		s.kunjungan[k.ID] = &k
		s.unitOf[k.ID] = kun[i].UnitID
		s.urutan = append(s.urutan, k.ID)
		s.seqKun = max(s.seqKun, angkaAkhir(k.ID))
		kunci := kunciNomor(kun[i].UnitID, k.PoliKode, k.TitikLayanan, k.Tanggal)
		s.seqNomor[kunci] = max(s.seqNomor[kunci], angkaAkhir(k.Nomor))
		if k.Bayar.NoKuitansi != "" {
			kw := kun[i].UnitID + "|" + k.Bayar.Dibayar.In(WIB).Format("200601")
			s.seqKw[kw] = max(s.seqKw[kw], angkaAkhir(k.Bayar.NoKuitansi))
		}
		for _, batal := range k.Bayar.Batal {
			if batal.Dibayar.IsZero() || batal.NoKuitansi == "" {
				continue
			}
			kw := kun[i].UnitID + "|" + batal.Dibayar.In(WIB).Format("200601")
			s.seqKw[kw] = max(s.seqKw[kw], angkaAkhir(batal.NoKuitansi))
		}
	}
	s.simpan = p
	return nil
}

// angkaAkhir mengambil angka di ujung kode, mis. "V-0012" -> 12, "KW/MANTANGAI/2026/12/0003" -> 3.
func angkaAkhir(kode string) int {
	i := strings.LastIndexAny(kode, "-/")
	n, err := strconv.Atoi(kode[i+1:])
	if err != nil {
		return 0
	}
	return n
}
