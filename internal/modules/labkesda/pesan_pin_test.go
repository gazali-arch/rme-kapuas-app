package labkesda

import (
	"fmt"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

func TestPesanPINKosongDanSalah(t *testing.T) {
	if got := pesan(fmt.Errorf("tanda tangan: %w", auth.ErrPINKosong)); got != "Isi PIN tanda tangan." {
		t.Errorf("PIN kosong = %q", got)
	}
	if got := pesan(fmt.Errorf("tanda tangan: %w", auth.ErrPINSalah)); got != "PIN tanda tangan tidak sesuai." {
		t.Errorf("PIN salah = %q", got)
	}
}
