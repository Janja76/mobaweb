package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Check of a site folder before publishing. Everything runs on the owner's
// computer; nothing is sent anywhere. Three levels:
//   error — something will be broken online (missing file, wrong letter case…)
//   warn  — it will work, but is risky (a secret key in a script, http:// on https)
//   tip   — a recommendation (title, description, big images)

type CheckIssue struct {
	Level string `json:"level"` // error / warn / tip
	File  string `json:"file"`
	Msg   string `json:"msg"`
}

type CheckReport struct {
	Files  int          `json:"files"`
	Pages  int          `json:"pages"`
	Errors int          `json:"errors"`
	Warns  int          `json:"warns"`
	Tips   int          `json:"tips"`
	Issues []CheckIssue `json:"issues"`
	More   int          `json:"more"` // issues not listed (over the limit)
}

const maxCheckIssues = 150

var (
	reAttr     = regexp.MustCompile(`(?is)\b(href|src|action|poster|data-src)\s*=\s*("([^"]*)"|'([^']*)')`)
	reSrcset   = regexp.MustCompile(`(?is)\bsrcset\s*=\s*("([^"]*)"|'([^']*)')`)
	reCSSURL   = regexp.MustCompile(`(?i)url\(\s*(?:"([^"]*)"|'([^']*)'|([^)'"\s]+))\s*\)`)
	reCSSImp   = regexp.MustCompile(`(?i)@import\s+(?:"([^"]*)"|'([^']*)')`)
	reTitle    = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	reMetaDesc = regexp.MustCompile(`(?is)<meta[^>]+name\s*=\s*["']description["'][^>]*>`)
	reContent  = regexp.MustCompile(`(?is)content\s*=\s*["']\s*([^"']*?)\s*["']`)
	reTagOpen  = regexp.MustCompile(`(?is)<(script|img|iframe|link|source|video|audio|embed)\b[^>]*>`)
	reStyleTag = regexp.MustCompile(`(?is)<style[^>]*>(.*?)</style>|\bstyle\s*=\s*"([^"]*)"`)
	reComment  = regexp.MustCompile(`(?s)<!--.*?-->`)
	reScripts  = regexp.MustCompile(`(?is)(<script\b[^>]*>)(.*?)</script>`)
	reTagAny   = regexp.MustCompile(`(?is)<[a-z][^>]*>`)
	reLinkRes  = regexp.MustCompile(`(?i)rel\s*=\s*["']?(stylesheet|icon|preload|manifest|apple-touch-icon)`)
	reJWT      = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{8,}\.(eyJ[A-Za-z0-9_-]{8,})\.[A-Za-z0-9_-]{8,}`)
	rePassword = regexp.MustCompile(`(?i)\b(password|passwd|lozinka|secret|api[_-]?secret)\b\s*[:=]\s*["'][^"'\s]{4,}["']`)
	secretRx   = []struct {
		re  *regexp.Regexp
		msg string
		en  string
	}{
		{regexp.MustCompile(`-----BEGIN (?:RSA |EC |OPENSSH |DSA )?PRIVATE KEY-----`), "privatni ključ", "a private key"},
		{regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`), "AWS ključ", "an AWS key"},
		{regexp.MustCompile(`\bsk_live_[0-9A-Za-z]{16,}`), "Stripe tajni ključ", "a Stripe secret key"},
		{regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{36,}`), "GitHub token", "a GitHub token"},
		{regexp.MustCompile(`\bxox[abpr]-[A-Za-z0-9-]{10,}`), "Slack token", "a Slack token"},
		{regexp.MustCompile(`\bsk-(?:proj-)?[A-Za-z0-9_-]{32,}`), "API ključ (OpenAI ili sličan)", "an API key (OpenAI or similar)"},
	}
	riskyExt = map[string]bool{".sql": true, ".bak": true, ".env": true, ".db": true, ".sqlite": true, ".key": true, ".pem": true, ".zip": false, ".log": true, ".php": true}
	imageExt = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true, ".bmp": true, ".tif": true, ".tiff": true}
)

func checkSite(dir string) (*CheckReport, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if fi, err := os.Stat(abs); err != nil || !fi.IsDir() {
		return nil, fmt.Errorf(tr("folder ne postoji: %s", "the folder does not exist: %s"), dir)
	}
	files := map[string]int64{}  // rel -> size
	lower := map[string]string{} // lowercased rel -> rel
	err = filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p != abs && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(abs, p)
		rel = filepath.ToSlash(rel)
		if !validPath(rel) || strings.HasPrefix(rel, "_data/") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		files[rel] = info.Size()
		lower[strings.ToLower(rel)] = rel
		if len(files) > maxFilesPerSite {
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	rep := &CheckReport{Files: len(files), Issues: []CheckIssue{}}
	seen := map[string]bool{}
	add := func(level, file, msg string) {
		k := level + "|" + file + "|" + msg
		if seen[k] {
			return
		}
		seen[k] = true
		switch level {
		case "error":
			rep.Errors++
		case "warn":
			rep.Warns++
		default:
			rep.Tips++
		}
		if len(rep.Issues) >= maxCheckIssues {
			rep.More++
			return
		}
		rep.Issues = append(rep.Issues, CheckIssue{level, file, msg})
	}
	if len(files) == 0 {
		add("error", "", tr("folder je prazan", "the folder is empty"))
		return rep, nil
	}
	if _, ok := files["index.html"]; !ok {
		if alt, ok := lower["index.html"]; ok {
			add("error", alt, tr("početna stranica mora da se zove tačno index.html (mala slova)", "the home page must be named exactly index.html (lowercase)"))
		} else {
			add("error", "", tr("u folderu nema index.html (početna stranica)", "the folder has no index.html (the home page)"))
		}
	}

	exists := func(p string) bool { _, ok := files[p]; return ok }
	// resolve: like the gateway (folder → index.html, "page" → page.html)
	resolve := func(p string) (string, bool) {
		if p == "" {
			p = "index.html"
		}
		cands := []string{p}
		if strings.HasSuffix(p, "/") || p == "." {
			cands = []string{strings.TrimSuffix(p, "/") + "/index.html"}
		} else {
			cands = append(cands, p+"/index.html", p+".html", p+".json")
		}
		for _, c := range cands {
			c = strings.TrimPrefix(path.Clean("/"+c), "/")
			if exists(c) {
				return c, true
			}
		}
		return cands[0], false
	}
	checkRef := func(file, ref string, kind string) {
		ref = strings.TrimSpace(ref)
		if ref == "" || strings.ContainsAny(ref, "{}$`") || strings.HasPrefix(ref, "<") {
			return // template placeholders, script expressions
		}
		low := strings.ToLower(ref)
		switch {
		case strings.HasPrefix(low, "file:") || (len(ref) > 2 && ref[1] == ':' && (ref[2] == '\\' || ref[2] == '/')):
			add("error", file, fmt.Sprintf(tr("„%s“ je putanja sa tvog računara; na internetu ne postoji", "“%s” is a path on your computer; it does not exist online"), short(ref)))
			return
		case strings.HasPrefix(low, "http://"):
			if kind == "res" {
				add("warn", file, fmt.Sprintf(tr("„%s“ se učitava preko http://; na https sajtu pregledač ga blokira. Promeni u https://", "“%s” loads over http://; on an https site the browser blocks it. Change it to https://"), short(ref)))
			}
			return
		case strings.HasPrefix(low, "https:") || strings.HasPrefix(low, "//") || strings.HasPrefix(low, "mailto:") ||
			strings.HasPrefix(low, "tel:") || strings.HasPrefix(low, "#") || strings.HasPrefix(low, "data:") ||
			strings.HasPrefix(low, "javascript:") || strings.HasPrefix(low, "sms:") || strings.HasPrefix(low, "whatsapp:") ||
			strings.HasPrefix(low, "viber:") || strings.HasPrefix(low, "blob:") || strings.HasPrefix(low, "about:"):
			return
		}
		if i := strings.IndexAny(ref, "?#"); i >= 0 {
			ref = ref[:i]
		}
		if ref == "" {
			return
		}
		if strings.Contains(ref, "\\") {
			add("error", file, fmt.Sprintf(tr("„%s“: u linkovima se koristi / a ne \\", "“%s”: links use / not \\"), short(ref)))
			return
		}
		if u, err := url.PathUnescape(ref); err == nil {
			ref = u
		}
		var target string
		if strings.HasPrefix(ref, "/") {
			target = strings.TrimPrefix(ref, "/")
		} else {
			base := path.Dir(file)
			joined := path.Join(base, ref)
			if strings.HasPrefix(joined, "..") {
				add("error", file, fmt.Sprintf(tr("„%s“ vodi van foldera sajta", "“%s” points outside the site folder"), short(ref)))
				return
			}
			target = joined
			if strings.HasSuffix(ref, "/") {
				target += "/"
			}
		}
		for _, pre := range []string{"_forms/", "_data/", "_moba/", "_book/"} {
			if strings.HasPrefix(target, pre) {
				return // served by Moba and the gateway
			}
		}
		if b := path.Base(target); b == "_book.js" || b == "_forma.js" || b == "_status" {
			return // the booking block and the form script, served by the gateway (also as /s/<site>/_book.js)
		}
		got, ok := resolve(target)
		if ok {
			return
		}
		if real, ok := lower[strings.ToLower(got)]; ok {
			add("error", file, fmt.Sprintf(tr("„%s“: fajl se zove „%s“. Na računaru radi, na internetu ne (velika i mala slova se razlikuju)", "“%s”: the file is called “%s”. It works on your computer but not online (upper and lower case differ)"), short(ref), real))
			return
		}
		what := tr("link vodi na stranicu koja ne postoji", "the link leads to a page that does not exist")
		if kind == "res" {
			what = tr("fajl ne postoji", "the file does not exist")
		}
		add("error", file, fmt.Sprintf(tr("„%s“: %s", "“%s”: %s"), short(ref), what))
	}

	rels := make([]string, 0, len(files))
	for r := range files {
		rels = append(rels, r)
	}
	sort.Strings(rels)
	for _, rel := range rels {
		size := files[rel]
		ext := strings.ToLower(path.Ext(rel))
		if strings.ContainsAny(rel, " ") {
			add("tip", rel, tr("ime fajla ima razmak; bolje je crtica (npr. moja-slika.jpg)", "the file name has a space; a hyphen is better (e.g. my-photo.jpg)"))
		}
		if imageExt[ext] && size > 1<<20 {
			add("tip", rel, fmt.Sprintf(tr("slika ima %.1f MB; smanji je (do oko 300 KB za veb), sajt će se brže otvarati", "the image is %.1f MB; make it smaller (around 300 KB for the web) and the site will open faster"), float64(size)/(1<<20)))
		} else if size > 10<<20 {
			add("warn", rel, fmt.Sprintf(tr("fajl ima %.0f MB; posetioci će ga dugo učitavati", "the file is %.0f MB; visitors will wait long for it"), float64(size)/(1<<20)))
		}
		if riskyExt[ext] {
			add("warn", rel, tr("ovaj fajl će biti javno dostupan svima; ako ne treba posetiocima, skloni ga iz foldera", "this file will be public to everyone; if visitors do not need it, move it out of the folder"))
		}
		isHTML := ext == ".html" || ext == ".htm"
		isCSS := ext == ".css"
		isText := isHTML || isCSS || ext == ".js" || ext == ".mjs" || ext == ".json" || ext == ".txt" || ext == ".xml"
		if !isText || size > 5<<20 {
			continue
		}
		b, err := os.ReadFile(filepath.Join(abs, filepath.FromSlash(rel))) // #nosec G304 -- putanja je u folderu podataka ili sajta i proverena je (validPath, heš, ID sajta)
		if err != nil {
			continue
		}
		text := string(b)
		scanSecrets(rel, text, add)
		if isHTML {
			rep.Pages++
			body := reComment.ReplaceAllString(text, "")
			// script bodies: no link checking inside (they are code)
			body = reScripts.ReplaceAllString(body, "$1</script>")
			resTags := map[string]bool{}
			for _, t := range reTagOpen.FindAllString(body, -1) {
				resTags[t] = true
			}
			for _, tag := range reTagAny.FindAllString(body, -1) {
				isRes := resTags[tag] && !strings.HasPrefix(strings.ToLower(tag), "<link") ||
					(strings.HasPrefix(strings.ToLower(tag), "<link") && reLinkRes.MatchString(tag))
				for _, m := range reAttr.FindAllStringSubmatch(tag, -1) {
					v := m[3] + m[4]
					kind := "link"
					if isRes || strings.EqualFold(m[1], "src") || strings.EqualFold(m[1], "poster") || strings.EqualFold(m[1], "data-src") {
						kind = "res"
					}
					if strings.EqualFold(m[1], "action") {
						kind = "link"
					}
					checkRef(rel, v, kind)
				}
				for _, m := range reSrcset.FindAllStringSubmatch(tag, -1) {
					for _, part := range strings.Split(m[2]+m[3], ",") {
						if f := strings.Fields(part); len(f) > 0 {
							checkRef(rel, f[0], "res")
						}
					}
				}
			}
			for _, m := range reStyleTag.FindAllStringSubmatch(body, -1) {
				checkCSS(rel, m[1]+m[2], checkRef)
			}
			if tag := reExpiresMeta.FindString(text); tag != "" {
				c := reMetaContent.FindStringSubmatch(tag)
				if c == nil {
					add("warn", rel, tr("<meta name=\"moba-expires\"> nema vreme (content); stranica neće isteći", "<meta name=\"moba-expires\"> has no time (content); the page will not expire"))
				} else if at, ok := parseLocalTime(c[1]); !ok {
					add("warn", rel, fmt.Sprintf(tr("„%s“ u <meta name=\"moba-expires\"> nije vreme koje Moba razume, pa stranica neće isteći; primer: 2026-12-31 18:00", "„%s“ in <meta name=\"moba-expires\"> is not a time Moba understands, so the page will not expire; example: 2026-12-31 18:00"), c[1]))
				} else if at.Before(time.Now()) {
					add("warn", rel, fmt.Sprintf(tr("stranica je istekla %s (<meta name=\"moba-expires\">); posetioci će videti da više nije dostupna", "the page expired on %s (<meta name=\"moba-expires\">); visitors will see it is no longer available"), at.Format("02.01.2006. 15:04")))
				}
			}
			if path.Base(rel) != "404.html" && !strings.HasPrefix(rel, "google") {
				t := reTitle.FindStringSubmatch(text)
				if t == nil || strings.TrimSpace(t[1]) == "" {
					add("tip", rel, tr("stranica nema naslov (<title>); on se vidi na kartici pregledača i u Google pretrazi", "the page has no title (<title>); it shows on the browser tab and in Google search"))
				}
				md := reMetaDesc.FindString(text)
				if md == "" {
					add("tip", rel, tr("stranica nema opis (<meta name=\"description\">); Google ga prikazuje ispod naslova", "the page has no description (<meta name=\"description\">); Google shows it under the title"))
				} else if c := reContent.FindStringSubmatch(md); c == nil || c[1] == "" {
					add("tip", rel, tr("opis stranice (<meta name=\"description\">) je prazan", "the page description (<meta name=\"description\">) is empty"))
				}
			}
		}
		if isCSS {
			checkCSS(rel, text, checkRef)
		}
	}
	return rep, nil
}

func checkCSS(file, css string, checkRef func(file, ref, kind string)) {
	for _, m := range reCSSURL.FindAllStringSubmatch(css, -1) {
		checkRef(file, m[1]+m[2]+m[3], "res")
	}
	for _, m := range reCSSImp.FindAllStringSubmatch(css, -1) {
		checkRef(file, m[1]+m[2], "res")
	}
}

func scanSecrets(file, text string, add func(level, file, msg string)) {
	for _, s := range secretRx {
		if s.re.MatchString(text) {
			add("warn", file, tr(s.msg+" u fajlu: svako ga može pročitati. Ukloni ga i zameni novim kod servisa koji ga je izdao", s.en+" in the file: anyone can read it. Remove it and get a new one from the service that issued it"))
		}
	}
	for _, m := range reJWT.FindAllStringSubmatch(text, 20) {
		raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(m[1], "="))
		if err != nil {
			continue
		}
		var claims map[string]any
		if json.Unmarshal(raw, &claims) != nil {
			continue
		}
		if role, _ := claims["role"].(string); role == "service_role" {
			add("warn", file, tr("Supabase „service_role“ ključ u fajlu: on zaobilazi sva pravila baze. Na sajt ide samo „anon“ ključ", "Supabase “service_role” key in the file: it bypasses all database rules. Only the “anon” key belongs on a site"))
		}
	}
	if rePassword.MatchString(text) {
		add("warn", file, tr("u fajlu izgleda stoji lozinka ili tajna; sve u folderu sajta je javno", "the file seems to contain a password or secret; everything in the site folder is public"))
	}
}

func short(s string) string {
	if r := []rune(s); len(r) > 60 {
		return string(r[:57]) + "…"
	}
	return s
}
