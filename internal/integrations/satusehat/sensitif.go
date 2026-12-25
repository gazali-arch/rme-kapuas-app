package satusehat

import (
	"fmt"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/laporan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

// Diagnosis sensitif (HIV, TB, jiwa berat) DITAHAN dari pengiriman SATUSEHAT sampai ada keputusan hukum
// (daftar-keputusan.md butir 6). Definisi "sensitif" memakai satu sumber dengan penyamaran laporan dan rawat jalan:
// laporan.DxSensitif (rajal.DxTB, HIV B20-B24 dan Z21, dan daftar data/klinis/jiwa-berat-kode.csv). Paket ini boleh
// mengimpor laporan dan rajal karena keduanya tidak mengimpor satusehat (tidak ada siklus), dan penyaringan terjadi
// di EncounterRanap, jadi pemanggil (cmd/server) tidak perlu berubah.

// sensitif menyatakan satu diagnosis tergolong sensitif.
func sensitif(d Dx) bool {
	return laporan.DxSensitif([]rajal.Dx{{Kode: d.Kode, Display: d.Display}})
}

// saringSensitif memisahkan diagnosis yang boleh dikirim dari jumlah yang ditahan. Urutan yang boleh dikirim tetap.
func saringSensitif(dx []Dx) (boleh []Dx, ditahan int) {
	for _, d := range dx {
		if sensitif(d) {
			ditahan++
			continue
		}
		boleh = append(boleh, d)
	}
	return boleh, ditahan
}

// PeringatanDxDitahan adalah catatan pra-kirim (kolom peringatan outbox) bahwa ada diagnosis yang ditahan. Hanya
// memuat jumlah, tidak pernah kode, nama, atau golongan diagnosisnya.
func PeringatanDxDitahan(n int) string {
	return fmt.Sprintf("%d diagnosis ditahan dari pengiriman (kebijakan data sensitif, menunggu keputusan hukum)", n)
}
