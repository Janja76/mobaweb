package main

import "net/http"

// Cities a Moba owner can choose for the public map of the network. The owner
// picks one (or lets the panel suggest the nearest from the device's location);
// only the city is ever sent to the gateway, never an address or coordinates.

type City struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
}

var cities = []City{
	{"beograd", "Beograd", 44.80, 20.47},
	{"novi-sad", "Novi Sad", 45.25, 19.85},
	{"nis", "Niš", 43.32, 21.90},
	{"kragujevac", "Kragujevac", 44.01, 20.92},
	{"subotica", "Subotica", 46.10, 19.67},
	{"zrenjanin", "Zrenjanin", 45.38, 20.39},
	{"pancevo", "Pančevo", 44.87, 20.64},
	{"cacak", "Čačak", 43.89, 20.35},
	{"krusevac", "Kruševac", 43.58, 21.33},
	{"kraljevo", "Kraljevo", 43.72, 20.69},
	{"novi-pazar", "Novi Pazar", 43.14, 20.52},
	{"smederevo", "Smederevo", 44.66, 20.93},
	{"leskovac", "Leskovac", 43.00, 21.95},
	{"uzice", "Užice", 43.86, 19.84},
	{"vranje", "Vranje", 42.55, 21.90},
	{"valjevo", "Valjevo", 44.27, 19.89},
	{"sabac", "Šabac", 44.75, 19.69},
	{"sombor", "Sombor", 45.77, 19.11},
	{"pozarevac", "Požarevac", 44.62, 21.19},
	{"pirot", "Pirot", 43.15, 22.59},
	{"zajecar", "Zaječar", 43.90, 22.28},
	{"kikinda", "Kikinda", 45.83, 20.47},
	{"sremska-mitrovica", "Sremska Mitrovica", 44.97, 19.61},
	{"jagodina", "Jagodina", 43.98, 21.26},
	{"vrsac", "Vršac", 45.12, 21.30},
	{"bor", "Bor", 44.07, 22.10},
	{"prokuplje", "Prokuplje", 43.23, 21.59},
	{"loznica", "Loznica", 44.53, 19.22},
	{"pozega", "Požega", 43.85, 20.04},
	{"arilje", "Arilje", 43.75, 20.10},
	{"ivanjica", "Ivanjica", 43.58, 20.23},
	{"gornji-milanovac", "Gornji Milanovac", 44.02, 20.46},
	{"arandjelovac", "Aranđelovac", 44.31, 20.56},
	{"paracin", "Paraćin", 43.86, 21.41},
	{"cuprija", "Ćuprija", 43.93, 21.37},
	{"negotin", "Negotin", 44.23, 22.53},
	{"prijepolje", "Prijepolje", 43.39, 19.65},
	{"priboj", "Priboj", 43.58, 19.53},
	{"bajina-basta", "Bajina Bašta", 43.97, 19.57},
	{"zlatibor", "Zlatibor", 43.73, 19.70},
	{"indjija", "Inđija", 45.05, 20.08},
	{"ruma", "Ruma", 45.01, 19.82},
	{"stara-pazova", "Stara Pazova", 44.98, 20.16},
	{"backa-palanka", "Bačka Palanka", 45.25, 19.39},
	{"vrbas", "Vrbas", 45.57, 19.64},
	{"becej", "Bečej", 45.62, 20.03},
	{"senta", "Senta", 45.93, 20.08},
	{"apatin", "Apatin", 45.67, 18.98},
	{"kula", "Kula", 45.61, 19.53},
	{"lazarevac", "Lazarevac", 44.38, 20.26},
	{"obrenovac", "Obrenovac", 44.65, 20.20},
	{"mladenovac", "Mladenovac", 44.44, 20.69},
	{"velika-plana", "Velika Plana", 44.33, 21.08},
	{"smederevska-palanka", "Smederevska Palanka", 44.37, 20.96},
	{"trstenik", "Trstenik", 43.62, 21.00},
	{"vrnjacka-banja", "Vrnjačka Banja", 43.62, 20.89},
	{"aleksinac", "Aleksinac", 43.54, 21.71},
	{"knjazevac", "Knjaževac", 43.57, 22.26},
	{"kosovska-mitrovica", "Kosovska Mitrovica", 42.89, 20.87},
	{"pristina", "Priština", 42.66, 21.17},
	{"prizren", "Prizren", 42.21, 20.74},
	{"podgorica", "Podgorica", 42.44, 19.26},
	{"niksic", "Nikšić", 42.77, 18.94},
	{"budva", "Budva", 42.29, 18.84},
	{"sarajevo", "Sarajevo", 43.86, 18.41},
	{"banja-luka", "Banja Luka", 44.77, 17.19},
	{"mostar", "Mostar", 43.34, 17.81},
	{"tuzla", "Tuzla", 44.54, 18.67},
	{"bijeljina", "Bijeljina", 44.76, 19.21},
	{"zagreb", "Zagreb", 45.81, 15.98},
	{"split", "Split", 43.51, 16.44},
	{"rijeka", "Rijeka", 45.33, 14.44},
	{"osijek", "Osijek", 45.55, 18.69},
	{"ljubljana", "Ljubljana", 46.05, 14.51},
	{"maribor", "Maribor", 46.55, 15.65},
	{"skoplje", "Skoplje", 41.99, 21.43},
	{"bitolj", "Bitolj", 41.03, 21.33},
	{"sofija", "Sofija", 42.70, 23.32},
	{"bukurest", "Bukurešt", 44.43, 26.10},
	{"temisvar", "Temišvar", 45.75, 21.23},
	{"budimpesta", "Budimpešta", 47.50, 19.04},
	{"segedin", "Segedin", 46.25, 20.15},
	{"bec", "Beč", 48.21, 16.37},
	{"tirana", "Tirana", 41.33, 19.82},
	{"solun", "Solun", 40.64, 22.94},
	{"atina", "Atina", 37.98, 23.73},
	{"berlin", "Berlin", 52.52, 13.40},
	{"minhen", "Minhen", 48.14, 11.58},
	{"frankfurt", "Frankfurt", 50.11, 8.68},
	{"cirih", "Cirih", 47.37, 8.54},
	{"pariz", "Pariz", 48.86, 2.35},
	{"london", "London", 51.51, -0.13},
	{"rim", "Rim", 41.90, 12.50},
	{"milano", "Milano", 45.46, 9.19},
	{"stokholm", "Stokholm", 59.33, 18.07},
	{"amsterdam", "Amsterdam", 52.37, 4.90},
	{"prag", "Prag", 50.08, 14.44},
	{"bratislava", "Bratislava", 48.15, 17.11},
	{"varsava", "Varšava", 52.23, 21.01},
	{"istanbul", "Istanbul", 41.01, 28.98},
	{"moskva", "Moskva", 55.75, 37.62},
	{"madrid", "Madrid", 40.42, -3.70},
}

var cityByID = func() map[string]City {
	m := map[string]City{}
	for _, c := range cities {
		m[c.ID] = c
	}
	return m
}()

func apiCities(w http.ResponseWriter, r *http.Request) { writeJSON(w, cities) }

// handleMap: how many computers of the network are in each city. Only cities with
// at least one computer; nothing about who they are.
func (g *Gateway) handleMap(w http.ResponseWriter) {
	type spot struct {
		City
		N int `json:"n"`
	}
	count := map[string]int{}
	for _, id := range g.totals.Cities() {
		count[id]++
	}
	out := []spot{}
	for _, c := range cities {
		if n := count[c.ID]; n > 0 {
			out = append(out, spot{c, n})
		}
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	writeJSON(w, out)
}
