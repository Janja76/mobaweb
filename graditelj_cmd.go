package main

import (
	"errors"
	"os"
	"path/filepath"
	"time"
)

// runGBuilderSample: `moba graditelj-primer VRSTA STIL FOLDER` writes the
// example site of a kind of business (with its example prices and form), the
// way the panel's preview shows it. For looking at the styles without Moba
// running.
func runGBuilderSample(args []string) error {
	if len(args) != 3 {
		return errors.New("upotreba: moba graditelj-primer VRSTA STIL FOLDER")
	}
	k := gKindByID(args[0])
	if k == nil {
		return errors.New("nepoznata vrsta")
	}
	s := newGSite(k.ID)
	if args[1] != "-" {
		s.Style = args[1]
	}
	s.Name = map[string]string{"frizer": "Salon Lana", "restoran": "Kafana Stari hrast", "radnja": "Cvećara Latica", "majstor": "Majstor Dragan", "skola": "Škola jezika Most", "smestaj": "Apartman Vidik", "proslave": "Igraonica Balon", "oprema": "Žurka Servis", "prazno": "Moja firma"}[k.ID]
	s.Phone, s.Viber, s.Email = "063 123 4567", true, "info@primer.rs"
	s.Address, s.City, s.Lat, s.Lon = "Kralja Petra 12", "Požega", "43.8456", "20.0367"
	s.Instagram = "primer"
	in := gInput{Records: map[string][]map[string]string{}, Forms: map[string]FormDef{}, Preview: true, Now: time.Now()}
	if k.Collection != "" {
		in.Records[k.Collection] = k.Records
	}
	if k.Form != nil {
		f := *k.Form
		in.Forms[f.Name] = f
	}
	in.Busy = [][2]string{{time.Now().AddDate(0, 0, 3).Format("2006-01-02"), time.Now().AddDate(0, 0, 6).Format("2006-01-02")}, {time.Now().AddDate(0, 0, 12).Format("2006-01-02"), time.Now().AddDate(0, 0, 14).Format("2006-01-02")}}
	for rel, b := range renderGSite(s, in) {
		p := filepath.Join(args[2], filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(p, b, 0o600); err != nil {
			return err
		}
	}
	return nil
}
