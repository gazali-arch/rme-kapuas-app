package rajal

import (
	"sync"
	"time"
)

// JendelaAuditView adalah rentang waktu entri audit VIEW yang sama (pelaku + kunjungan + jenis bagian sensitif)
// tidak dicatat ulang. Nilainya 30 menit, sama dengan idle timeout sesi petugas (AGENTS 3.7): muat ulang atau
// kembali ke layar yang sama dalam satu sesi aktif dianggap satu akses, sedangkan akses setelah sesi
// kedaluwarsa dicatat lagi. Hanya duplikasi VIEW yang dikurangi; entri audit tidak pernah dihapus.
const JendelaAuditView = 30 * time.Minute

// batasKunciAuditView membatasi jumlah kunci yang disimpan agar memori tidak membengkak.
const batasKunciAuditView = 10000

// peredamAudit menyimpan waktu pencatatan terakhir per kunci di memori. Nilai nol siap dipakai dan aman
// untuk dipakai bersamaan.
type peredamAudit struct {
	mu       sync.Mutex
	terakhir map[string]time.Time
	// sekarang dapat diganti dalam uji; nil memakai time.Now.
	sekarang func() time.Time
}

// perlu melaporkan apakah kunci harus dicatat sekarang, dan bila ya, menandainya sebagai sudah dicatat.
func (p *peredamAudit) perlu(kunci string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	if p.sekarang != nil {
		now = p.sekarang()
	}
	if t, ok := p.terakhir[kunci]; ok && now.Sub(t) < JendelaAuditView {
		return false
	}
	if p.terakhir == nil {
		p.terakhir = map[string]time.Time{}
	}
	if len(p.terakhir) >= batasKunciAuditView {
		for k, t := range p.terakhir {
			if now.Sub(t) >= JendelaAuditView {
				delete(p.terakhir, k)
			}
		}
		if len(p.terakhir) >= batasKunciAuditView {
			// Semua masih dalam jendela: buang seluruhnya. Akibatnya paling buruk entri dicatat ulang.
			p.terakhir = map[string]time.Time{}
		}
	}
	p.terakhir[kunci] = now
	return true
}
