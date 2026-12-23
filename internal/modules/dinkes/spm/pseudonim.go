package spm

import (
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
)

// PanjangKunciMin adalah panjang kunci pseudonim minimal (byte).
const PanjangKunciMin = 32

// ErrKunciLemah dikembalikan bila kunci kurang dari PanjangKunciMin byte atau hanya satu byte yang diulang.
var ErrKunciLemah = errors.New("spm: kunci pseudonim kurang dari 32 byte atau hanya satu byte berulang")

// pesanPseudonim menyusun pesan HMAC: indikator, byte 0x00, lalu pasienID. Pemisah 0x00 mencegah ("AB","C") dan
// ("A","BC") menghasilkan pesan yang sama.
func pesanPseudonim(indikator, pasienID string) []byte {
	p := make([]byte, 0, len(indikator)+1+len(pasienID))
	p = append(p, indikator...)
	p = append(p, 0)
	return append(p, pasienID...)
}

// Pseudonim menghitung "SPM-<SINGKAT>-v1-<12 hex besar>" dari HMAC-SHA256(kunci, indikator 0x00 pasienID), diambil
// 48 bit pertama. Indikator berbeda memberi hasil berbeda untuk orang yang sama sehingga tidak terhubung lintas indikator
// (keputusan sengaja). pasienID tidak boleh kosong atau berspasi di tepi; tidak ada trim diam-diam.
func Pseudonim(kunci []byte, indikator string, pasienID string) (string, error) {
	if err := kunciSah(kunci); err != nil {
		return "", err
	}
	ind, err := CariIndikator(indikator)
	if err != nil {
		return "", err
	}
	if err := cekPasienID(pasienID); err != nil {
		return "", err
	}
	m := hmac.New(sha256.New, kunci)
	m.Write(pesanPseudonim(indikator, pasienID))
	return fmt.Sprintf("SPM-%s-v1-%X", ind.Singkat, m.Sum(nil)[:6]), nil
}

func cekPasienID(id string) error {
	if id == "" {
		return errors.New("spm: id pasien kosong")
	}
	if id != strings.TrimSpace(id) {
		return errors.New("spm: id pasien berspasi di tepi; perbaiki di sumber data")
	}
	return nil
}
