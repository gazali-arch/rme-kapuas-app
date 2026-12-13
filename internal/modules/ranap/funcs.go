package ranap

import (
	"fmt"
	"html/template"
	"strings"
)

// Funcs mengembalikan fungsi bantu template khusus rawat inap.
func Funcs() template.FuncMap {
	return template.FuncMap{
		"lower": strings.ToLower,
		// dict membuat peta dari pasangan kunci dan nilai untuk memanggil sub-template dengan banyak argumen.
		"dict": func(kv ...any) (map[string]any, error) {
			if len(kv)%2 != 0 {
				return nil, fmt.Errorf("dict: jumlah argumen ganjil")
			}
			m := make(map[string]any, len(kv)/2)
			for i := 0; i < len(kv); i += 2 {
				k, ok := kv[i].(string)
				if !ok {
					return nil, fmt.Errorf("dict: kunci bukan teks")
				}
				m[k] = kv[i+1]
			}
			return m, nil
		},
	}
}
