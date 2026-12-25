package satusehat

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Penyusun Bundle FHIR Rawat Inap (koleksi Postman SATUSEHAT "02 Pelayanan - Rawat Inap": Encounter class IMP saat
// pulang, dengan diagnosis pulang DD). Referensi ke sumber daya yang ID SATUSEHAT-nya belum dimiliki aplikasi (Patient,
// Practitioner, Location, Organization, ServiceRequest) belum dapat diisi dengan benar; payload memakai pengenal yang
// ada (NIK, nama) dan setiap kekurangan dicatat sebagai peringatan pra-kirim, tanpa memblokir penyimpanan layanan klinis
// (AGENTS 8B.D).

// JenisEncounterRanap adalah jenis pekerjaan pengiriman Encounter rawat inap.
const JenisEncounterRanap = "ENCOUNTER_RANAP"

// Dx adalah satu diagnosis ICD-10.
type Dx struct{ Kode, Display string }

// MasukanRanap adalah data rawat inap yang dikirim.
type MasukanRanap struct {
	OrgID      string // ID Organization Puskesmas di SATUSEHAT; kosong bila belum dikonfigurasi
	RawatID    string
	NIK        string
	NamaPasien string
	DPJP       string
	Masuk      time.Time
	Pulang     time.Time
	Hari       int
	Kelas      string // "1", "2", "3"
	Bed        string
	Dx         []Dx
	CaraPulang string // kode cara pulang aplikasi: SEMBUH, MEMBAIK, DIRUJUK, APS, MENINGGAL
	Keterangan string // kondisi/rencana kontrol pada resume
}

// dispositionPulang memetakan cara pulang ke HL7 discharge-disposition.
var dispositionPulang = map[string][2]string{
	"SEMBUH":    {"home", "Home"},
	"MEMBAIK":   {"home", "Home"},
	"DIRUJUK":   {"other-hcf", "Other healthcare facility"},
	"APS":       {"aadvice", "Left against advice"},
	"MENINGGAL": {"exp", "Expired"},
}

// uuidDari menghasilkan UUID deterministik dari teks, sehingga payload yang sama selalu memuat ID yang sama.
func uuidDari(s string) string {
	h := sha256.Sum256([]byte(s))
	h[6] = (h[6] & 0x0f) | 0x50
	h[8] = (h[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

func waktu(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// EncounterRanap menyusun Bundle transaction berisi Encounter (selesai) dan Condition diagnosis pulang, beserta
// peringatan pra-kirim.
func EncounterRanap(in MasukanRanap) ([]byte, []string, error) {
	var peringatan []string
	org := in.OrgID
	if org == "" {
		org = "{{Org_id}}"
		peringatan = append(peringatan, "ID Organization Puskesmas di SATUSEHAT belum dikonfigurasi")
	}
	subjek := map[string]any{"display": in.NamaPasien}
	if in.NIK != "" {
		subjek["identifier"] = map[string]string{"system": "https://fhir.kemkes.go.id/id/nik", "value": in.NIK}
	} else {
		peringatan = append(peringatan, "NIK pasien kosong")
	}
	peringatan = append(peringatan,
		"ID IHS pasien belum tercatat (perlu dicari lewat NIK ke SATUSEHAT sebelum kirim)",
		"ID IHS dokter penanggung jawab belum tercatat",
		"ID Location ruang dan tempat tidur di SATUSEHAT belum ada",
		"ServiceRequest Surat Perintah Rawat belum terkirim")

	dxKirim, ditahan := saringSensitif(in.Dx)
	if ditahan > 0 {
		peringatan = append(peringatan, PeringatanDxDitahan(ditahan))
	}
	diagnosis := []map[string]any{}
	entri := []map[string]any{}
	for i, d := range dxKirim {
		id := uuidDari(in.RawatID + "|dx|" + d.Kode)
		entri = append(entri, map[string]any{
			"fullUrl": "urn:uuid:" + id,
			"resource": map[string]any{
				"resourceType":   "Condition",
				"clinicalStatus": map[string]any{"coding": []map[string]string{{"system": "http://terminology.hl7.org/CodeSystem/condition-clinical", "code": "active", "display": "Active"}}},
				"category":       []map[string]any{{"coding": []map[string]string{{"system": "http://terminology.hl7.org/CodeSystem/condition-category", "code": "encounter-diagnosis", "display": "Encounter Diagnosis"}}}},
				"code":           map[string]any{"coding": []map[string]string{{"system": "http://hl7.org/fhir/sid/icd-10", "code": d.Kode, "display": d.Display}}},
				"subject":        subjek,
				"encounter":      map[string]string{"reference": "urn:uuid:" + uuidDari(in.RawatID+"|encounter")},
				"recordedDate":   waktu(in.Pulang),
			},
			"request": map[string]string{"method": "POST", "url": "Condition"},
		})
		diagnosis = append(diagnosis, map[string]any{
			"condition": map[string]string{"reference": "urn:uuid:" + id, "display": d.Display},
			"use":       map[string]any{"coding": []map[string]string{{"system": "http://terminology.hl7.org/CodeSystem/diagnosis-role", "code": "DD", "display": "Discharge diagnosis"}}},
			"rank":      i + 1,
		})
	}
	if len(in.Dx) == 0 {
		peringatan = append(peringatan, "diagnosis pulang kosong")
	}

	lokasi := map[string]any{
		"location": map[string]string{"display": strings.TrimSpace("Tempat tidur " + in.Bed)},
		"period":   map[string]string{"start": waktu(in.Masuk), "end": waktu(in.Pulang)},
	}
	if in.Kelas == "1" || in.Kelas == "2" || in.Kelas == "3" {
		lokasi["extension"] = []map[string]any{{
			"url": "https://fhir.kemkes.go.id/r4/StructureDefinition/ServiceClass",
			"extension": []map[string]any{
				{"url": "value", "valueCodeableConcept": map[string]any{"coding": []map[string]string{{"system": "http://terminology.kemkes.go.id/CodeSystem/locationServiceClass-Inpatient", "code": in.Kelas, "display": "Kelas " + in.Kelas}}}},
				{"url": "upgradeClassIndicator", "valueCodeableConcept": map[string]any{"coding": []map[string]string{{"system": "http://terminology.kemkes.go.id/CodeSystem/locationUpgradeClass", "code": "kelas-tetap", "display": "Kelas Tetap Perawatan"}}}},
			},
		}}
	} else {
		peringatan = append(peringatan, "kelas perawatan tempat tidur tidak dikenal")
	}

	disp, ok := dispositionPulang[in.CaraPulang]
	if !ok {
		disp = [2]string{"oth", "Other"}
		peringatan = append(peringatan, "cara pulang tidak dapat dipetakan ke discharge-disposition")
	}
	pulang := map[string]any{"coding": []map[string]string{{"system": "http://terminology.hl7.org/CodeSystem/discharge-disposition", "code": disp[0], "display": disp[1]}}}
	if t := strings.TrimSpace(in.Keterangan); t != "" {
		pulang["text"] = t
	}

	enc := map[string]any{
		"resourceType": "Encounter",
		"identifier":   []map[string]string{{"system": "http://sys-ids.kemkes.go.id/encounter/" + org, "value": in.RawatID}},
		"status":       "finished",
		"class":        map[string]string{"system": "http://terminology.hl7.org/CodeSystem/v3-ActCode", "code": "IMP", "display": "inpatient encounter"},
		"subject":      subjek,
		"participant": []map[string]any{{
			"type":       []map[string]any{{"coding": []map[string]string{{"system": "http://terminology.hl7.org/CodeSystem/v3-ParticipationType", "code": "ATND", "display": "attender"}}}},
			"individual": map[string]string{"display": in.DPJP},
		}},
		"period":    map[string]string{"start": waktu(in.Masuk), "end": waktu(in.Pulang)},
		"length":    map[string]any{"value": in.Hari, "unit": "d", "system": "http://unitsofmeasure.org", "code": "d"},
		"location":  []map[string]any{lokasi},
		"diagnosis": diagnosis,
		"statusHistory": []map[string]any{
			{"status": "in-progress", "period": map[string]string{"start": waktu(in.Masuk), "end": waktu(in.Pulang)}},
			{"status": "finished", "period": map[string]string{"start": waktu(in.Pulang), "end": waktu(in.Pulang)}},
		},
		"hospitalization": map[string]any{"dischargeDisposition": pulang},
		"serviceProvider": map[string]string{"reference": "Organization/" + org},
	}
	semua := append([]map[string]any{{
		"fullUrl":  "urn:uuid:" + uuidDari(in.RawatID+"|encounter"),
		"resource": enc,
		"request":  map[string]string{"method": "POST", "url": "Encounter"},
	}}, entri...)
	b, err := json.Marshal(map[string]any{"resourceType": "Bundle", "type": "transaction", "entry": semua})
	if err != nil {
		return nil, nil, fmt.Errorf("susun Bundle rawat inap %s: %w", in.RawatID, err)
	}
	return b, peringatan, nil
}
