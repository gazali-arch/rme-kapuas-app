package loket

import (
	"sync"
	"time"
)

// JendelaAuditBuka adalah rentang waktu pembukaan pasien luar jangkauan yang sama (pelaku + pasien + jenis) tidak
// dicatat ulang. Nilainya 30 menit, sama dengan JendelaAuditView di modul rajal (idle timeout sesi, AGENTS 3.7);
// polanya disalin kecil di sini agar loket tidak mengimpor rajal. Entri audit tidak pernah dihapus.
const JendelaAuditBuka = 30 * time.Minute

const batasKunciAuditBuka = 10000

// peredamBuka menyimpan waktu pencatatan terakhir per kunci. Nilai nol siap dipakai dan aman dipakai bersamaan.
// Memakai kunci sendiri, bukan Store.mu, supaya tidak menambah beban kunci store.
type peredamBuka struct {
	mu       sync.Mutex
	terakhir map[string]time.Time
}

// perlu melaporkan apakah kunci harus dicatat pada waktu now, dan bila ya, menandainya sudah dicatat.
func (p *peredamBuka) perlu(kunci string, now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if t, ok := p.terakhir[kunci]; ok && now.Sub(t) < JendelaAuditBuka {
		return false
	}
	if p.terakhir == nil {
		p.terakhir = map[string]time.Time{}
	}
	if len(p.terakhir) >= batasKunciAuditBuka {
		for k, t := range p.terakhir {
			if now.Sub(t) >= JendelaAuditBuka {
				delete(p.terakhir, k)
			}
		}
		if len(p.terakhir) >= batasKunciAuditBuka {
			p.terakhir = map[string]time.Time{} // paling buruk entri dicatat ulang
		}
	}
	p.terakhir[kunci] = now
	return true
}

// lepas menghapus tanda kunci, dipakai bila penulisan jejak gagal agar pembukaan berikutnya dicatat.
func (p *peredamBuka) lepas(kunci string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.terakhir, kunci)
}
