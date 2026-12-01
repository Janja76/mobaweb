package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Import into a collection from CSV (Excel "Save as CSV", Supabase, WooCommerce…),
// Excel .xlsx (first sheet) or JSON (array of objects). Two steps: preview
// (columns + suggested mapping), then import with the chosen mapping.

const maxImportBytes = 8 << 20

type table struct {
	cols []string
	rows [][]string
}

func parseTable(filename string, b []byte) (*table, error) {
	switch strings.ToLower(path.Ext(filename)) {
	case ".xlsx":
		return parseXLSX(b)
	case ".json":
		return parseJSONTable(b)
	case ".xls":
		return nil, errors.New("stari .xls format nije podržan: u Excelu sačuvaj kao .xlsx ili .csv")
	default:
		return parseCSV(b)
	}
}

func finishTable(rows [][]string) (*table, error) {
	// drop fully empty rows
	var clean [][]string
	for _, r := range rows {
		empty := true
		for _, c := range r {
			if strings.TrimSpace(c) != "" {
				empty = false
				break
			}
		}
		if !empty {
			clean = append(clean, r)
		}
	}
	if len(clean) < 1 {
		return nil, errors.New("fajl je prazan")
	}
	cols := clean[0]
	t := &table{}
	for i, c := range cols {
		c = strings.TrimSpace(c)
		if c == "" {
			c = "kolona " + strconv.Itoa(i+1)
		}
		t.cols = append(t.cols, c)
	}
	for _, r := range clean[1:] {
		row := make([]string, len(t.cols))
		for i := range row {
			if i < len(r) {
				row[i] = strings.TrimSpace(r[i])
			}
		}
		t.rows = append(t.rows, row)
	}
	if len(t.rows) > maxRecords {
		return nil, fmt.Errorf("previše redova (najviše %d)", maxRecords)
	}
	return t, nil
}

func parseCSV(b []byte) (*table, error) {
	b = bytes.TrimPrefix(b, []byte("\xEF\xBB\xBF"))
	if !utf8.Valid(b) {
		// old Excel exports are often Windows-1250 (Central European)
		b = []byte(decode1250(b))
	}
	first := string(b)
	if i := strings.IndexAny(first, "\r\n"); i >= 0 {
		first = first[:i]
	}
	sep := ','
	best := strings.Count(first, ",")
	for _, c := range []rune{';', '\t', '|'} {
		if n := strings.Count(first, string(c)); n > best {
			sep, best = c, n
		}
	}
	r := csv.NewReader(bytes.NewReader(b))
	r.Comma = sep
	r.LazyQuotes = true
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("CSV nije ispravan: %v", err)
	}
	return finishTable(rows)
}

func decode1250(b []byte) string {
	m := map[byte]rune{0x8A: 'Š', 0x9A: 'š', 0x8E: 'Ž', 0x9E: 'ž', 0xC8: 'Č', 0xE8: 'č', 0xC6: 'Ć', 0xE6: 'ć', 0xD0: 'Đ', 0xF0: 'đ',
		0x96: '–', 0x97: '—', 0x84: '„', 0x93: '“', 0x94: '”', 0x92: '’', 0x91: '‘', 0x80: '€'}
	var sb strings.Builder
	for _, c := range b {
		if r, ok := m[c]; ok {
			sb.WriteRune(r)
		} else if c < 0x80 {
			sb.WriteByte(c)
		} else {
			sb.WriteRune(rune(c)) // close enough for the rest of Latin-2
		}
	}
	return sb.String()
}

func jsonValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		if x {
			return "da"
		}
		return "ne"
	default:
		b, _ := json.Marshal(x)
		return string(b)
	}
}

func parseJSONTable(b []byte) (*table, error) {
	b = bytes.TrimPrefix(b, []byte("\xEF\xBB\xBF"))
	var root any
	if err := json.Unmarshal(b, &root); err != nil {
		return nil, fmt.Errorf("JSON nije ispravan: %v", err)
	}
	var arr []any
	switch x := root.(type) {
	case []any:
		arr = x
	case map[string]any: // {"items":[…]}, {"data":[…]}, {"proizvodi":[…]} …
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if a, ok := x[k].([]any); ok && len(a) > 0 {
				if _, isObj := a[0].(map[string]any); isObj {
					arr = a
					break
				}
			}
		}
	}
	if arr == nil {
		return nil, errors.New("JSON mora biti niz objekata, npr. [{\"naziv\":\"…\"}]")
	}
	var cols []string
	idx := map[string]int{}
	var objs []map[string]any
	for _, it := range arr {
		o, ok := it.(map[string]any)
		if !ok {
			continue
		}
		objs = append(objs, o)
		keys := make([]string, 0, len(o))
		for k := range o {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if _, ok := idx[k]; !ok {
				idx[k] = len(cols)
				cols = append(cols, k)
			}
		}
	}
	rows := [][]string{cols}
	for _, o := range objs {
		r := make([]string, len(cols))
		for k, v := range o {
			r[idx[k]] = jsonValue(v)
		}
		rows = append(rows, r)
	}
	return finishTable(rows)
}

// ---------- minimal .xlsx reader (first sheet; values as shown text) ----------

type xlsxRel struct {
	ID     string `xml:"Id,attr"`
	Target string `xml:"Target,attr"`
}

func parseXLSX(b []byte) (*table, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, errors.New("fajl nije ispravan .xlsx")
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}
	read := func(name string) ([]byte, error) {
		f, ok := files[name]
		if !ok {
			return nil, fmt.Errorf("u .xlsx nedostaje %s", name)
		}
		if f.UncompressedSize64 > 64<<20 {
			return nil, errors.New("tabela je prevelika")
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return io.ReadAll(io.LimitReader(rc, 64<<20))
	}
	// first sheet: workbook.xml → r:id → workbook.xml.rels → target
	sheetPath := "xl/worksheets/sheet1.xml"
	if wb, err := read("xl/workbook.xml"); err == nil {
		var w struct {
			Sheets []struct {
				RID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
			} `xml:"sheets>sheet"`
		}
		if xml.Unmarshal(wb, &w) == nil && len(w.Sheets) > 0 {
			if rb, err := read("xl/_rels/workbook.xml.rels"); err == nil {
				var rels struct {
					Rels []xlsxRel `xml:"Relationship"`
				}
				if xml.Unmarshal(rb, &rels) == nil {
					for _, r := range rels.Rels {
						if r.ID == w.Sheets[0].RID {
							t := strings.TrimPrefix(r.Target, "/")
							if !strings.HasPrefix(t, "xl/") {
								t = "xl/" + t
							}
							sheetPath = t
						}
					}
				}
			}
		}
	}
	var shared []string
	if sb, err := read("xl/sharedStrings.xml"); err == nil {
		var sst struct {
			SI []struct {
				T string `xml:"t"`
				R []struct {
					T string `xml:"t"`
				} `xml:"r"`
			} `xml:"si"`
		}
		if xml.Unmarshal(sb, &sst) == nil {
			for _, si := range sst.SI {
				s := si.T
				for _, r := range si.R {
					s += r.T
				}
				shared = append(shared, s)
			}
		}
	}
	sx, err := read(sheetPath)
	if err != nil {
		return nil, err
	}
	var sheet struct {
		Rows []struct {
			C []struct {
				R  string `xml:"r,attr"`
				T  string `xml:"t,attr"`
				V  string `xml:"v"`
				IS struct {
					T string `xml:"t"`
				} `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := xml.Unmarshal(sx, &sheet); err != nil {
		return nil, errors.New("list tabele nije ispravan")
	}
	var rows [][]string
	for _, row := range sheet.Rows {
		var out []string
		for i, c := range row.C {
			col := i
			if c.R != "" {
				col = colIndex(strings.ToUpper(strings.TrimLeft(c.R, "$")))
			}
			if col < 0 || col > 16384 {
				continue
			}
			for len(out) <= col {
				out = append(out, "")
			}
			v := c.V
			switch c.T {
			case "s":
				if n, err := strconv.Atoi(c.V); err == nil && n >= 0 && n < len(shared) {
					v = shared[n]
				}
			case "inlineStr":
				v = c.IS.T
			case "b":
				if v == "1" {
					v = "da"
				} else {
					v = "ne"
				}
			}
			out[col] = v
		}
		rows = append(rows, out)
	}
	return finishTable(rows)
}

// colIndex: "B7" → 1
func colIndex(ref string) int {
	n := 0
	for _, r := range ref {
		if r < 'A' || r > 'Z' {
			break
		}
		n = n*26 + int(r-'A'+1)
	}
	return n - 1
}

// ---------- column name → field name ----------

var notFieldChar = regexp.MustCompile(`[^\p{L}0-9 _-]+`)

func fieldFromColumn(c string) string {
	c = strings.TrimSpace(notFieldChar.ReplaceAllString(c, " "))
	c = strings.Join(strings.Fields(c), " ")
	if len([]rune(c)) > 40 {
		c = string([]rune(c)[:40])
	}
	if c == "" || !fieldNameRe.MatchString(c) {
		return ""
	}
	return c
}

func normName(s string) string {
	s = strings.ToLower(s)
	r := strings.NewReplacer("č", "c", "ć", "c", "š", "s", "ž", "z", "đ", "dj", " ", "", "_", "", "-", "")
	return r.Replace(s)
}

// ---------- API ----------

func (n *Node) apiImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Filename   string            `json:"filename"`
		Content    string            `json:"content"` // base64
		Preview    bool              `json:"preview"`
		Collection string            `json:"collection"`
		Create     bool              `json:"create"`
		Mode       string            `json:"mode"`
		Mapping    map[string]string `json:"mapping"` // column → field ("" = skip)
		Replace    bool              `json:"replace"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxImportBytes*2)).Decode(&req); err != nil {
		http.Error(w, "fajl je prevelik ili neispravan (najviše 8 MB)", http.StatusBadRequest)
		return
	}
	raw, err := base64.StdEncoding.DecodeString(req.Content)
	if err != nil || len(raw) == 0 {
		http.Error(w, "fajl nije stigao", http.StatusBadRequest)
		return
	}
	t, err := parseTable(req.Filename, raw)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.Preview {
		// suggested mapping: same name as an existing field, else a new field
		var fields []string
		for _, c := range n.data.Collections() {
			if c.Name == req.Collection {
				fields = c.Fields
			}
		}
		suggest := map[string]string{}
		for _, col := range t.cols {
			suggest[col] = ""
			for _, f := range fields {
				if normName(f) == normName(col) {
					suggest[col] = f
				}
			}
			if suggest[col] == "" && len(fields) == 0 {
				suggest[col] = fieldFromColumn(col)
			}
		}
		sample := t.rows
		if len(sample) > 5 {
			sample = sample[:5]
		}
		base := strings.TrimSuffix(path.Base(strings.ReplaceAll(req.Filename, "\\", "/")), path.Ext(req.Filename))
		writeJSON(w, map[string]any{"columns": t.cols, "sample": sample, "total": len(t.rows),
			"suggest": suggest, "suggest_name": slugName(base)})
		return
	}
	// build records with the chosen mapping
	var used []string
	seen := map[string]bool{}
	for _, col := range t.cols {
		f := strings.TrimSpace(req.Mapping[col])
		if f != "" && !seen[f] {
			seen[f] = true
			used = append(used, f)
		}
	}
	if len(used) == 0 {
		http.Error(w, "nijedna kolona nije povezana sa poljem", http.StatusBadRequest)
		return
	}
	name := strings.ToLower(strings.TrimSpace(req.Collection))
	if req.Create {
		mode := req.Mode
		if mode == "" {
			mode = modePublic
		}
		if err := n.data.SaveCollection(Collection{Name: name, Mode: mode, Fields: used}); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	} else if err := n.data.EnsureCollection(name, modePublic, used); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var recs []map[string]string
	for _, row := range t.rows {
		rec := map[string]string{}
		for i, col := range t.cols {
			if f := strings.TrimSpace(req.Mapping[col]); f != "" && row[i] != "" {
				rec[f] = row[i]
			}
		}
		if len(rec) > 0 {
			recs = append(recs, rec)
		}
	}
	added, err := n.data.Import(name, recs, req.Replace)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	n.logf("uvezeno %d stavki u „%s“", added, name)
	n.dataChanged()
	writeJSON(w, map[string]any{"ok": true, "imported": added})
}

// Import adds many records at once (one disk write).
func (d *DataStore) Import(name string, recs []map[string]string, replace bool) (int, error) {
	clean := make([]map[string]string, 0, len(recs))
	for i, r := range recs {
		c, err := cleanData(r)
		if err != nil {
			return 0, fmt.Errorf("red %d: %v", i+2, err)
		}
		clean = append(clean, c)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.findLocked(name) < 0 {
		return 0, errors.New("nema te kolekcije")
	}
	rs := cloneRecs(d.recs[name])
	if replace {
		rs = nil
	}
	if len(rs)+len(clean) > maxRecords {
		return 0, fmt.Errorf("kolekcija bi imala više od %d stavki", maxRecords)
	}
	now := time.Now().Unix()
	for i, c := range clean {
		// keep file order: created rises by row
		rs = append(rs, Record{ID: newRecordID(), Created: now, Updated: now + int64(i), Data: c})
	}
	if err := d.commitRecsLocked(name, rs); err != nil {
		return 0, err
	}
	return len(clean), nil
}
