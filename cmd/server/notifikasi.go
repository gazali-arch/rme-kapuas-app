package main

import (
	"context"
	"log"

	"github.com/gazali-arch/rme-kapuas-app/internal/integrations/satusehat"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/lab"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/notifikasi"
)

// sumberNotifikasi mendaftarkan isi lonceng per peran. Hanya jumlah dan tautan ke daftar kerja, tanpa data pasien.
func sumberNotifikasi(n *notifikasi.Layanan, lk *loket.Store, rj *rajal.Store, labor *lab.Store, farmasi *apotek.Store,
	inap *ranap.Store, antrean *satusehat.Store) {
	boleh := func(sess auth.Session, izin auth.Izin) bool { return auth.Boleh(sess.Aktif.Peran, izin) }
	adaLab := func(vid string) bool { return len(rj.Get(vid).Multi["lab"]) > 0 }

	// Rawat Jalan: pasien menunggu dan hasil lab yang sudah divalidasi untuk pasien yang sedang diperiksa.
	n.Tambah(func(_ context.Context, sess auth.Session, unit string) []notifikasi.Butir {
		if !boleh(sess, auth.IzinAntreanPoli) {
			return nil
		}
		u := lk.UnitByID(unit)
		tunggu, siap, kritis := 0, 0, 0
		for _, b := range lk.HariIni(u, "") {
			if b.Poli.HanyaRanap || b.K.Jenis != "Sakit" && b.K.Jenis != "Sehat" && b.K.Jenis != "CKG" {
				continue
			}
			switch b.K.Status {
			case "MENUNGGU", "DIPANGGIL":
				tunggu++
			case "DIPERIKSA":
				if !adaLab(b.K.ID) {
					continue
				}
				if hasil, _, ok := labor.HasilTervalidasi(b.K.ID); ok {
					siap++
					for _, x := range hasil {
						if x.Kritis {
							kritis++
							break
						}
					}
				}
			}
		}
		return []notifikasi.Butir{
			{Teks: "hasil lab dengan nilai kritis", Href: "/rme/poli", Jumlah: kritis, Penting: true},
			{Teks: "hasil lab siap dibaca", Href: "/rme/poli", Jumlah: siap - kritis},
			{Teks: "pasien menunggu di Rawat Jalan", Href: "/rme/poli", Jumlah: tunggu},
		}
	})
	// UGD: pasien yang belum ditriase.
	n.Tambah(func(_ context.Context, sess auth.Session, unit string) []notifikasi.Butir {
		if !boleh(sess, auth.IzinIGD) {
			return nil
		}
		belum := 0
		for _, b := range lk.HariIni(lk.UnitByID(unit), "UGD") {
			if b.K.Aktif() {
				if _, ok := inap.CatatanTriase(b.K.ID); !ok {
					belum++
				}
			}
		}
		return []notifikasi.Butir{{Teks: "pasien UGD belum ditriase", Href: "/rme/igd?tab=ugd", Jumlah: belum, Penting: true}}
	})
	// Laboratorium: order yang belum divalidasi.
	n.Tambah(func(_ context.Context, sess auth.Session, unit string) []notifikasi.Butir {
		if !boleh(sess, auth.IzinLab) {
			return nil
		}
		tunggu := 0
		for _, b := range lk.HariIni(lk.UnitByID(unit), "") {
			if b.K.Status != "BATAL" && adaLab(b.K.ID) {
				if _, _, ok := labor.HasilTervalidasi(b.K.ID); !ok {
					tunggu++
				}
			}
		}
		return []notifikasi.Butir{{Teks: "permintaan lab belum divalidasi", Href: "/rme/lab", Jumlah: tunggu}}
	})
	// Apotek: resep pemeriksaan selesai yang belum diserahkan, dan peringatan stok.
	n.Tambah(func(ctx context.Context, sess auth.Session, unit string) []notifikasi.Butir {
		if !boleh(sess, auth.IzinApotek) {
			return nil
		}
		resep := 0
		for _, b := range lk.HariIni(lk.UnitByID(unit), "") {
			if e := rj.Get(b.K.ID); e.Selesai && len(e.Resep) > 0 {
				if _, sudah := farmasi.Penyerahan(b.K.ID); !sudah {
					resep++
				}
			}
		}
		out := []notifikasi.Butir{{Teks: "resep menunggu diserahkan", Href: "/rme/apotek", Jumlah: resep}}
		if p, err := farmasi.RingkasanPeringatan(ctx, unit, lk.Now()); err == nil {
			out = append(out, notifikasi.Butir{Teks: "peringatan stok obat (kedaluwarsa, hampir kedaluwarsa, menipis)", Href: "/rme/apotek/peringatan", Jumlah: p.JumlahBadge()})
		} else {
			log.Printf("pemberitahuan stok: %v", err)
		}
		return out
	})
	// Kasir: tagihan belum dibayar dan setoran retribusi Pustu yang belum diterima.
	n.Tambah(func(_ context.Context, sess auth.Session, unit string) []notifikasi.Butir {
		if !boleh(sess, auth.IzinKasir) {
			return nil
		}
		u := lk.UnitByID(unit)
		belum := 0
		for _, b := range lk.HariIni(u, "") {
			if b.K.Status != "BATAL" && b.K.Bayar.Status == "BELUM" && b.K.Bayar.Total > 0 {
				belum++
			}
		}
		setor := 0
		for _, s := range lk.RetribusiPustu(u, "").Menunggu {
			if s.DiterimaOleh == "" {
				setor++
			}
		}
		return []notifikasi.Butir{
			{Teks: "setoran retribusi Pustu belum diterima", Href: "/rme/loket/kasir", Jumlah: setor, Penting: true},
			{Teks: "tagihan belum dibayar", Href: "/rme/loket/kasir", Jumlah: belum},
		}
	})
	// Pustu: kiriman obat, resep yang belum diserahkan, dan retribusi yang belum disetor.
	n.Tambah(func(_ context.Context, sess auth.Session, unit string) []notifikasi.Butir {
		desa := sess.Aktif.Desa
		if !boleh(sess, auth.IzinPustu) || desa == "" {
			return nil
		}
		u := lk.UnitByID(unit)
		kiriman := 0
		for _, d := range farmasi.DistribusiUnit(unit, desa) {
			if d.Status == apotek.StatusDikirim {
				kiriman++
			}
		}
		resep := 0
		for _, b := range lk.JejaringHariIni(u, desa) {
			if e := rj.Get(b.K.ID); e.Selesai && len(e.Resep) > 0 {
				if _, sudah := farmasi.Penyerahan(b.K.ID); !sudah {
					resep++
				}
			}
		}
		return []notifikasi.Butir{
			{Teks: "kiriman obat menunggu diterima", Href: "/rme/pustu", Jumlah: kiriman, Penting: true},
			{Teks: "resep belum diserahkan", Href: "/rme/pustu", Jumlah: resep},
			{Teks: "kuitansi retribusi belum disetor", Href: "/rme/pustu#h-retribusi", Jumlah: len(lk.RetribusiPustu(u, desa).BelumDisetor)},
		}
	})
	// Admin Puskesmas: pengiriman SATUSEHAT yang gagal permanen (Dead-Letter Queue, AGENTS 9.3).
	n.Tambah(func(_ context.Context, sess auth.Session, unit string) []notifikasi.Butir {
		if !boleh(sess, auth.IzinAdmin) || antrean == nil {
			return nil
		}
		return []notifikasi.Butir{{Teks: "pengiriman SATUSEHAT gagal, perlu diperbaiki", Href: "/rme/admin/bridging",
			Jumlah: antrean.Ringkas(unit)[satusehat.StatusDeadLetter], Penting: true}}
	})
}
