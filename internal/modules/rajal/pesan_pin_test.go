package rajal

import (
	"fmt"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

func TestPesanTTDPINKosongDanSalah(t *testing.T) {
	kosong := fmt.Errorf("tanda tangan: %w", auth.ErrPINKosong)
	if got := pesanTTD(kosong); got != "Isi PIN tanda tangan." {
		t.Errorf("PIN kosong = %q", got)
	}
	salah := fmt.Errorf("tanda tangan: %w", auth.ErrPINSalah)
	if got := pesanTTD(salah); got != "PIN tanda tangan tidak sesuai." {
		t.Errorf("PIN salah = %q", got)
	}
}
