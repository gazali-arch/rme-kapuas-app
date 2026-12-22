package manajemen

import (
	"fmt"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

func TestPesanLokminPINKosongDanSalah(t *testing.T) {
	if got := pesanAmanLokmin(fmt.Errorf("%w: %w", ErrPIN, auth.ErrPINKosong)); got != "Isi PIN tanda tangan." {
		t.Errorf("PIN kosong = %q", got)
	}
	if got := pesanAmanLokmin(fmt.Errorf("%w: %w", ErrPIN, auth.ErrPINSalah)); got != "PIN tanda tangan tidak sesuai." {
		t.Errorf("PIN salah = %q", got)
	}
}
