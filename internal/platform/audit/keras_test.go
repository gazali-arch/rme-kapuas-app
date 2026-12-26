package audit

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

type pencatatGagal struct{ err error }

func (p pencatatGagal) Catat(context.Context, Entri) error { return p.err }
func (p pencatatGagal) Terbaru(context.Context, string, int) ([]Entri, error) {
	return nil, nil
}

type pencatatTunggu struct{}

func (pencatatTunggu) Catat(ctx context.Context, _ Entri) error {
	<-ctx.Done()
	return fmt.Errorf("pencatat menunggu: %w", ctx.Err())
}
func (pencatatTunggu) Terbaru(context.Context, string, int) ([]Entri, error) {
	return nil, nil
}

func TestCatatKerasBerhasil(t *testing.T) {
	m := NewMemori()
	now := time.Date(2026, 5, 1, 8, 0, 0, 0, time.UTC)
	oleh := Pelaku{UserID: "u1", Username: "kapus1", Peran: "kapus", FacilityID: "pkm1"}
	if err := CatatKeras(context.Background(), m, oleh, "EXPORT_DATA x", "t", now); err != nil {
		t.Fatalf("galat: %v", err)
	}
	got, _ := m.Terbaru(context.Background(), "pkm1", 5)
	if len(got) != 1 || got[0].Aksi != "EXPORT_DATA x" || got[0].Target != "t" || !got[0].Waktu.Equal(now) || got[0].Peran != "kapus" {
		t.Fatalf("entri tidak sesuai: %+v", got)
	}
}

func TestCatatKerasGalatDibungkus(t *testing.T) {
	dasar := errors.New("tabel sakit")
	err := CatatKeras(context.Background(), pencatatGagal{dasar}, Sebagai("kapus"), "a", "t", time.Now())
	if !errors.Is(err, dasar) {
		t.Fatalf("galat tidak dibungkus dengan %%w: %v", err)
	}
}

func TestCatatKerasNil(t *testing.T) {
	if err := CatatKeras(context.Background(), nil, Sebagai("kapus"), "a", "t", time.Now()); err == nil {
		t.Fatal("pencatat nil harus galat")
	}
}

func TestCatatKerasBatasWaktu(t *testing.T) {
	mulai := time.Now()
	err := CatatKeras(context.Background(), pencatatTunggu{}, Sebagai("kapus"), "a", "t", mulai)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("seharusnya melewati batas waktu: %v", err)
	}
	if d := time.Since(mulai); d > 5*time.Second {
		t.Fatalf("terlalu lama: %v", d)
	}
}

func (p pencatatGagal) TerbaruPeran(context.Context, string, string, int) ([]Entri, error) {
	return nil, nil
}
func (pencatatTunggu) TerbaruPeran(context.Context, string, string, int) ([]Entri, error) {
	return nil, nil
}
