#!/usr/bin/env python3
# Builds the mobaweb.net website in Serbian (root) and English (/en/).
# Run:  python3 build.py   → writes the .html files next to this script.
import os, html
HERE = os.path.dirname(os.path.abspath(__file__))
YEAR = 2026
DOMAIN = "mobaweb.rs"   # sajtovi korisnika: ime.mobaweb.rs
MAIN = "mobaweb.net"    # ovaj sajt, kapija i upravljanje (od 0.11.0)
REPO = "https://github.com/Janja76/mobaweb"   # javan kod (0.29.3)
LIC = REPO + "/blob/main/LICENSE"
VER = "1033"   # change after every edit of moba.css / moba.js, so browsers fetch the new files

PAGES = {  # key: (sr file, en file)
    "home": ("index.html", "index.html"), "how": ("kako-radi.html", "how-it-works.html"),
    "feat": ("mogucnosti.html", "features.html"), "guide": ("uputstvo.html", "guide.html"),
    "access": ("pristup.html", "access.html"), "terms": ("uslovi.html", "terms.html"), "nf": ("404.html", "404.html"), "priv": ("privatnost.html", "privacy.html"), "price": ("cene.html", "pricing.html"), "news": ("vesti.html", "news.html"),
    "acct": ("nalog/", "nalog/"),  # the account: a template the gateway fills in (not generated in the loop)
}
NAV = ["home", "how", "feat", "price", "guide", "access"]  # Vesti: in the strip on top (the latest one) and in the footer
T = {
 "sr": {"nav": {"home": "Početna", "how": "Kako radi", "feat": "Mogućnosti", "guide": "Uputstvo", "access": "Preuzimanje", "price": "Cene", "news": "Vesti", "terms": "Uslovi korišćenja", "priv": "Politika privatnosti"}, "abuse": "Prijavi zloupotrebu",
        "cta": "Budi online već danas!", "login": "Prijava", "myacc": "Moj nalog", "logout": "Odjava", "l_title": "Prijava na nalog", "l_mail": "Mejl", "l_pw": "Lozinka", "l_go": "Prijavi se", "l_forgot": "Zaboravljena lozinka?", "l_google": "Prijavi se preko Google-a", "l_github": "Prijavi se preko GitHub-a", "l_or": "ili mejlom i lozinkom", "l_note": "Nalog se otvara (registruje) samo u aplikaciji Moba.", "three": "Objavi svoj sajt u tri klika!", "addr": "tvoj-sajt", "menu": "Meni", "top": "Na vrh",
        "foot": "Moba objavljuje sajt pravo sa tvog računara. Bez zakupa hostinga i bez podešavanja servera.",
        "f_site": "Sajt", "f_help": "Pomoć", "rights": f'Kod je javan, pod licencom <a href="{LIC}" rel="noopener">FSL-1.1-ALv2</a>.', "code": "Kod na GitHub-u", "contact": "Kontakt i pitanja", "soc": "uskoro"},
 "en": {"nav": {"home": "Home", "how": "How it works", "feat": "Features", "guide": "Guide", "access": "Download", "price": "Pricing", "news": "News", "terms": "Terms of use", "priv": "Privacy policy"}, "abuse": "Report abuse",
        "cta": "Get online today!", "login": "Sign in", "myacc": "My account", "logout": "Sign out", "l_title": "Sign in to your account", "l_mail": "E-mail", "l_pw": "Password", "l_go": "Sign in", "l_forgot": "Forgot your password?", "l_google": "Sign in with Google", "l_github": "Sign in with GitHub", "l_or": "or with e-mail and password", "l_note": "An account can be opened (registered) only in the Moba app.", "three": "Publish your site in three clicks!", "addr": "your-site", "menu": "Menu", "top": "Back to top",
        "foot": "Moba publishes a website straight from your own computer. No hosting plan to rent and no server to set up.",
        "f_site": "Site", "f_help": "Help", "rights": f'The code is public, under the <a href="{LIC}" rel="noopener">FSL-1.1-ALv2</a> license.', "code": "Code on GitHub", "contact": "Contact and questions", "soc": "coming soon"},
}
I = {  # icons (stroke)
 "globe": '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.8 3 2.8 15 0 18M12 3c-2.8 3-2.8 15 0 18"/>',
 "pc": '<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M8 20h8M12 16v4"/>',
 "eye": '<path d="M2 12s3.6-7 10-7 10 7 10 7-3.6 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/>',
 "mail": '<rect x="3" y="5" width="18" height="14" rx="2"/><path d="m3 7 9 6 9-6"/>',
 "db": '<ellipse cx="12" cy="6" rx="8" ry="3"/><path d="M4 6v6c0 1.7 3.6 3 8 3s8-1.3 8-3V6M4 12v6c0 1.7 3.6 3 8 3s8-1.3 8-3v-6"/>',
 "cart": '<path d="M3 4h2l2.4 11h10.2L20 7H6.2"/><circle cx="9" cy="19" r="1.5"/><circle cx="17" cy="19" r="1.5"/>',
 "link": '<path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1"/>',
 "bell": '<path d="M6 9a6 6 0 1 1 12 0c0 6 2 7 2 7H4s2-1 2-7M10 20a2 2 0 0 0 4 0"/>',
 "key": '<circle cx="8" cy="15" r="4"/><path d="m11 12 9-9M16 7l3 3"/>',
 "shop": '<path d="M4 9 5.5 4h13L20 9M4 9v10h16V9M4 9h16M9 19v-6h6v6"/>',
 "cap": '<path d="m2 9 10-5 10 5-10 5L2 9zM6 11.5V16c2 2 10 2 12 0v-4.5"/>',
 "code": '<path d="m8 8-5 4 5 4M16 8l5 4-5 4M14 5l-4 14"/>',
 "lock": '<rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>',
 "up": '<path d="M12 19V5M6 11l6-6 6 6"/>', "burger": '<path d="M4 7h16M4 12h16M4 17h16"/>', "x": '<path d="M6 6l12 12M18 6 6 18"/>',
 "os_win": '<rect x="3" y="4" width="18" height="14" rx="1.5"/><path d="M3 8h18M6 6h.01M8.5 6h.01M9 21h6M12 18v3"/>',
 "os_mac": '<rect x="4" y="5" width="16" height="11" rx="1.5"/><path d="M2 19h20l-1.5-3h-17z"/>',
 "os_lin": '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="m7 10 3 2-3 2M12 15h5"/>',
 "gate": '<path d="M5 20V10a7 7 0 0 1 14 0v10M5 20h14"/>',
 "cal": '<rect x="3" y="5" width="18" height="16" rx="2"/><path d="M3 10h18M8 3v4M16 3v4M8 15h2M14 15h2"/>',
 "shield": '<path d="M12 3 4 6v6c0 5 3.5 8 8 9 4.5-1 8-4 8-9V6l-8-3z"/><path d="m8.5 12 2.5 2.5 4.5-5"/>',
 "clock": '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
 "undo": '<path d="M4 9h11a5 5 0 0 1 0 10H8"/><path d="M8 5 4 9l4 4"/>',
 "chart": '<path d="M4 20V4M4 20h16M8 16v-5M12 16V8M16 16v-3"/>',
 "img": '<rect x="3" y="4" width="18" height="16" rx="2"/><circle cx="9" cy="10" r="2"/><path d="m21 16-5-5-9 9"/>',
 "search": '<circle cx="11" cy="11" r="7"/><path d="m20 20-4-4M8.5 11l2 2 3.5-4"/>',
 "pen": '<path d="M4 20h4L19 9l-4-4L4 16v4z"/><path d="m13.5 6.5 4 4"/>',
 "hour": '<path d="M7 3h10M7 21h10M8 3c0 5 8 5 8 9s-8 4-8 9M16 3c0 5-8 5-8 9s8 4 8 9"/>',
 "user": '<circle cx="12" cy="8" r="4"/><path d="M4 21c1-4 4.5-6 8-6s7 2 8 6"/>',
}
MARK = '<svg class="mark" viewBox="0 0 32 32" aria-hidden="true"><circle cx="16" cy="16" r="15.6" fill="#0f1a3c"/><path d="M16,16L16.00,5.80M16,16L25.70,12.85M16,16L22.00,24.25M16,16L10.00,24.25M16,16L6.30,12.85M16.00,5.80L25.70,12.85L22.00,24.25L10.00,24.25L6.30,12.85Z" fill="none" stroke="#6fa0f0" stroke-width="1.4" stroke-linejoin="round"/><path class="mk-run" d="M16.00,5.80L25.70,12.85L22.00,24.25L10.00,24.25L6.30,12.85Z" fill="none" stroke="#fff" stroke-width="1.6" stroke-linecap="round" stroke-dasharray="7 53" pathLength="60"/><circle class="mk-n" style="animation-delay:0.0s" cx="16.00" cy="5.80" r="2.7" fill="#9fc6ff"/><circle class="mk-n" style="animation-delay:0.5s" cx="25.70" cy="12.85" r="2.7" fill="#9fc6ff"/><circle class="mk-n" style="animation-delay:1.0s" cx="22.00" cy="24.25" r="2.7" fill="#9fc6ff"/><circle class="mk-n" style="animation-delay:1.5s" cx="10.00" cy="24.25" r="2.7" fill="#9fc6ff"/><circle class="mk-n" style="animation-delay:2.0s" cx="6.30" cy="12.85" r="2.7" fill="#9fc6ff"/><circle cx="16" cy="16" r="4.6" fill="#fff"/><circle cx="16" cy="16" r="2.9" fill="#1f6fe5"/></svg>'
FAV = "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 32 32'%3E%3Ccircle cx='16' cy='16' r='15.6' fill='%230f1a3c'/%3E%3Cpath d='M16,16L16.00,5.80M16,16L25.70,12.85M16,16L22.00,24.25M16,16L10.00,24.25M16,16L6.30,12.85M16.00,5.80L25.70,12.85L22.00,24.25L10.00,24.25L6.30,12.85Z' fill='none' stroke='%236fa0f0' stroke-width='1.4' stroke-linejoin='round'/%3E%3Cpath d='M16.00,5.80L25.70,12.85L22.00,24.25L10.00,24.25L6.30,12.85Z' fill='none' stroke='%23fff' stroke-width='1.6' stroke-linecap='round' stroke-dasharray='7 53' pathLength='60'/%3E%3Ccircle cx='16.00' cy='5.80' r='2.7' fill='%239fc6ff'/%3E%3Ccircle cx='25.70' cy='12.85' r='2.7' fill='%239fc6ff'/%3E%3Ccircle cx='22.00' cy='24.25' r='2.7' fill='%239fc6ff'/%3E%3Ccircle cx='10.00' cy='24.25' r='2.7' fill='%239fc6ff'/%3E%3Ccircle cx='6.30' cy='12.85' r='2.7' fill='%239fc6ff'/%3E%3Ccircle cx='16' cy='16' r='4.6' fill='%23fff'/%3E%3Ccircle cx='16' cy='16' r='2.9' fill='%231f6fe5'/%3E%3C/svg%3E"

def ic(n, extra=""): return f'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"{extra}>{I[n]}</svg>'
SOC = {  # filled brand-neutral glyphs
 "Facebook": '<path fill="currentColor" d="M13.5 21v-7.5H16l.5-3h-3V8.6c0-.9.3-1.6 1.7-1.6h1.4V4.3C16.3 4.2 15.4 4 14.3 4 12 4 10.5 5.4 10.5 8v2.500H8v3h2.500V21z"/>',
 "Instagram": '<rect x="4" y="4" width="16" height="16" rx="4.5" fill="none" stroke="currentColor" stroke-width="2"/><circle cx="12" cy="12" r="3.6" fill="none" stroke="currentColor" stroke-width="2"/><circle cx="16.7" cy="7.3" r="1.1" fill="currentColor"/>',
 "YouTube": '<rect x="3" y="6" width="18" height="12" rx="4" fill="none" stroke="currentColor" stroke-width="2"/><path fill="currentColor" d="m10.5 9.5 4.5 2.5-4.5 2.500z"/>',
 "LinkedIn": '<path fill="currentColor" d="M5 9.500h3V19H5zM6.5 5a1.7 1.7 0 1 1 0 3.4 1.7 1.7 0 0 1 0-3.400zM10.5 9.500h2.900v1.300c.5-.9 1.6-1.6 3.1-1.6 2.6 0 3.5 1.6 3.5 4.200V19h-3v-5c0-1.2-.4-2-1.6-2s-1.9.9-1.9 2v5h-3z"/>',
}
# open profiles only; the other glyphs stay in SOC until MJ opens those accounts (to-do)
SOC_LINKS = {"Instagram": "https://www.instagram.com/moba.web/"}
def social(t):
    return '<div class="soc">' + "".join(f'<a href="{SOC_LINKS[n]}" target="_blank" rel="noopener" aria-label="Moba: {n}" title="Moba: {n}"><svg viewBox="0 0 24 24" aria-hidden="true">{p}</svg></a>' for n, p in SOC.items() if n in SOC_LINKS) + '</div>'

def page(lang, key, title, desc, body, hero_canvas=False):
    t = T[lang]; other = "en" if lang == "sr" else "sr"
    root = "" if lang == "sr" else "../"          # path to shared files
    if key in ("nf", "acct"): root = "/"          # the 404 page is shown at any address; the account lives under /nalog/
    def href(k, l=lang):                           # link from this page to page k in language l
        f = PAGES[k][0 if l == "sr" else 1]
        if key in ("nf", "acct"): return "/" + ("" if l == "sr" else "en/") + (PAGES["home"][0] if k in ("nf", "acct") else f)
        if l == lang: return f
        return (root + f) if l == "sr" else ("en/" + f)
    nav = "".join(f'<a href="{href(k)}"{" aria-current=\"page\"" if k == key else ""}>{t["nav"][k]}</a>' for k in NAV)
    langs = f'<div class="lang" role="group" aria-label="Jezik / Language"><a href="{href(key, "sr")}" lang="sr" hreflang="sr"{" aria-current=\"true\"" if lang == "sr" else ""}>SR</a><a href="{href(key, "en")}" lang="en" hreflang="en"{" aria-current=\"true\"" if lang == "en" else ""}>EN</a></div>'
    logo = f'<a class="logo" href="{href("home")}">{MARK}moba</a>'
    url = f"https://{MAIN}/" + ("" if lang == "sr" else "en/") + PAGES[key][0 if lang == "sr" else 1].replace("index.html", "")
    acct = (f'<div class="acct"><a class="acct-btn" href="/nalog/" data-in="{t["myacc"]}" data-out="{t["logout"]}">{ic("lock")}<span data-in="{t["myacc"]}">{t["login"]}</span></a>'
            f'<form class="acct-pop" method="post" action="/nalog/prijava" hidden><b>{t["l_title"]}</b>'
            f'<div class="acct-oa" hidden><a class="oa" data-p="google" href="/nalog/oauth/google" hidden>{t["l_google"]}</a><a class="oa" data-p="github" href="/nalog/oauth/github" hidden>{t["l_github"]}</a><span>{t["l_or"]}</span></div>'
            f'<label>{t["l_mail"]}<input name="email" type="email" autocomplete="username" required></label>'
            f'<label>{t["l_pw"]}<input name="lozinka" type="password" autocomplete="current-password" required></label>'
            f'<button class="btn" type="submit">{t["l_go"]}</button><a href="/nalog/zaboravljena">{t["l_forgot"]}</a><p>{t["l_note"]}</p></form></div>')
    alt = f"https://{MAIN}/" + ("" if other == "sr" else "en/") + PAGES[key][0 if other == "sr" else 1].replace("index.html", "")
    return f'''<!doctype html>
<html lang="{lang}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>{html.escape(title)}</title>{"<meta name=\"robots\" content=\"noindex\">" if key in ("nf", "acct") else ""}<meta name="description" content="{html.escape(desc)}">
<link rel="canonical" href="{url}"><link rel="alternate" hreflang="{lang}" href="{url}"><link rel="alternate" hreflang="{other}" href="{alt}">
<meta property="og:title" content="{html.escape(title)}"><meta property="og:description" content="{html.escape(desc)}"><meta property="og:type" content="website">
<link rel="icon" href="{FAV}">
<link rel="preload" href="{root}fonts/inter-latin-wght-normal.woff2" as="font" type="font/woff2" crossorigin><link rel="preload" href="{root}fonts/inter-latin-ext-wght-normal.woff2" as="font" type="font/woff2" crossorigin><link rel="preload" href="{root}fonts/inter-latin-wght-italic.woff2" as="font" type="font/woff2" crossorigin><link rel="stylesheet" href="{root}moba.css?v={VER}"><script src="{root}moba-rano.js?v={VER}"></script></head><body>
<div class="strip"><div class="wrap"><span class="addr">{t["addr"]}.{DOMAIN}</span><span class="tag">{t["three"]}</span><span class="sp"></span><a class="news-top" href="{href("news")}"><b>{t["nav"]["news"]}</b> {NEWS[0][2] if lang == "sr" else NEWS[0][4]}</a>{social(t)}</div></div>
<header class="bar"><div class="wrap">{logo}
 <button class="burger" aria-label="{t["menu"]}" aria-expanded="false" aria-controls="meni">{ic("burger")}{ic("x")}</button>
 <nav class="menu" id="meni">{nav}{langs}{acct}<a class="btn" href="{href("access")}">{t["cta"]}</a></nav></div></header><script src="{root}moba-glava.js?v={VER}"></script>
<main>
{body.replace("{ROOT}", root).replace("{ACCESS}", href("access")).replace("{HOW}", href("how")).replace("{GUIDE}", href("guide")).replace("{FEAT}", href("feat")).replace("{PRIV}", href("priv")).replace("{PRICE}", href("price")).replace("{ADDR}", t["addr"] + "." + DOMAIN)}
</main>
<footer><div class="wrap top"><div>{logo}<p>{t["foot"]}</p>{social(t)}</div>
 <div><h3>{t["f_site"]}</h3><ul>{"".join(f'<li><a href="{href(k)}">{t["nav"][k]}</a></li>' for k in ["home", "how", "feat", "news"])}<li><a href="{REPO}" rel="noopener">{t["code"]}</a></li></ul></div>
 <div><h3>{t["f_help"]}</h3><ul><li><a href="{href("guide")}">{t["nav"]["guide"]}</a></li><li><a href="{href("access")}?k=q#forma">{t["contact"]}</a></li><li><a href="{href("terms")}">{t["nav"]["terms"]}</a></li><li><a href="{href("priv")}">{t["nav"]["priv"]}</a></li><li><a href="{href("access")}?k=abuse#forma">{t["abuse"]}</a></li></ul></div></div>
 <div class="bot"><div class="wrap"><span>© <span id="yr">{YEAR}</span> {MAIN}. {t["rights"]}</span><span><a href="{href("terms")}">{t["nav"]["terms"]}</a> · <a href="{href("priv")}">{t["nav"]["priv"]}</a></span></div></div></footer>
<button id="up" aria-label="{t["top"]}" title="{t["top"]}">{ic("up")}</button>
<script src="{root}moba.js?v={VER}" defer></script></body></html>
'''

def hd(k, h, p="", c=False): return f'<div class="hd{" c" if c else ""}"><span class="k">{k}</span><h2>{h}</h2>{f"<p>{p}</p>" if p else ""}</div>'
def card(icon, h, p): return f'<div class="card"><div class="ic">{ic(icon)}</div><h3>{h}</h3><p>{p}</p></div>'
def band(h, p, btn): return f'<section class="band anon-only"><div class="wrap"><div class="addr">{{ADDR}}</div><h2>{h}</h2><p>{p}</p><a class="btn" href="{{ACCESS}}#preuzimanje">{btn}</a></div></section>'
def phero(h, p): return f'<section class="page-hero"><div class="wrap"><h1>{h}</h1><p>{p}</p></div></section>'
def shot(alt, en=False, img="panel"): return f'<div class="shot"><div class="chrome"><i></i><i></i><i></i><span>127.0.0.1:7777</span></div><img src="{{ROOT}}img/{img}{"-en" if en else ""}.webp?v={VER}" width="1650" height="960" loading="lazy" alt="{alt}"></div>'

C = {}
# ------------------------------------------------------------------ HOME
C["home"] = {
 "sr": ("Moba: tvoj sajt na internetu, pravo sa tvog računara",
  "Objavi sajt sa svog računara u tri klika, na adresi tvoj-sajt.mobaweb.rs. Bez zakupa hostinga, bez sopstvenog servera i bez podešavanja.",
  f'''<section class="hero"><div class="wrap"><div class="txt">
<div class="pill"><b><em>tvoj-sajt</em>.{DOMAIN}</b>Objavi svoj sajt u tri klika!</div>
<h1>Tvoj sajt na internetu, pravo sa tvog računara.</h1>
<p class="lead">Moba objavljuje folder sa tvog računara kao pravi sajt, sa svojom adresom i HTTPS-om. Trošak je minimalan, podešavanja nema, a sajt radi i kad ti je računar ugašen.</p>
<div class="cta"><a class="btn anon-only" href="{{ACCESS}}#preuzimanje">Preuzmi Mobu</a><a class="btn signed-only" href="/nalog/">Moj nalog</a><a class="btn demo" href="/_moba/demo/moba/" target="_blank" rel="noopener">Isprobaj demo</a><a class="btn ghost" href="{{HOW}}">Kako radi</a></div>
</div><div class="viz"><canvas id="net" aria-hidden="true"></canvas><div class="legend"><span><i style="background:#1f6fe5;box-shadow:0 0 0 2px #fff"></i>kapija</span><span><i style="background:#0f1a3c;box-shadow:0 0 0 2px #8fb8ff"></i>računari u mreži</span><span><i style="background:#8fb8ff"></i>kopije sajta idu komšijama</span><span><i style="background:#6fe0c0"></i>posete sajtovima</span></div></div></div></section>
<section class="counters" hidden aria-label="Moba u brojevima"><div class="wrap"><div>
<div class="cnt"><div class="ic">{ic("globe")}</div><div><b data-count="sites">–</b><span>objavljenih sajtova</span></div></div>
<div class="cnt"><div class="ic">{ic("pc")}</div><div><b data-count="nodes">–</b><span>računara je u mreži</span></div></div>
<div class="cnt"><div class="ic">{ic("eye")}</div><div><b data-count="views">–</b><span>prikazanih stranica</span></div></div>
</div></div></section>
<section class="s"><div class="wrap">{hd("Tri klika", "Od foldera na disku do sajta na internetu", "Ne zakupljuješ hosting, ne koristiš FTP i ne podešavaš ruter. Moba radi i preko običnog kućnog interneta.", True)}
<div class="g3"><div class="card step"><div class="n">1</div><h3>Izaberi folder sa sajtom</h3><p>Običan folder u kom je index.html. Sajt ostaje kod tebe, na tvom disku.</p></div>
<div class="card step"><div class="n">2</div><h3>Klikni „Objavi“</h3><p>Moba spakuje sajt, potpiše ga tvojim ključem i pošalje ga u mrežu.</p></div>
<div class="card step"><div class="n">3</div><h3>Izaberi ime</h3><p>Sajt je odmah na adresi ime.{DOMAIN}, sa HTTPS-om. Ko prvi zauzme ime, njegovo je.</p></div></div></div></section>
<section class="s alt"><div class="wrap"><div class="g2"><div>{hd("Jedan program", "Sve radiš iz jednog panela na svom računaru")}
<ul class="ck"><li>Objava sa proverom pre objave i istorijom, na tvom imenu ili sopstvenom domenu</li><li>Poruke sa kontakt formi, šifrovane tvojim ključem</li><li>Porudžbine sa kodom za praćenje i rezervacije termina</li><li>Ponuda, cenovnik i galerija bez posebne baze</li><li>Statistika poseta bez kolačića</li><li>Rezervna kopija i ključ za oporavak</li></ul>
<a class="btn line" href="{{FEAT}}">Sve mogućnosti</a> <a class="btn line" href="/_moba/demo/moba/" target="_blank" rel="noopener">Isprobaj panel u demou</a></div>{shot("Panel programa Moba sa probnim podacima: posete danas, nove poruke, termini i kopije kod komšija")}</div></div></section>
<section class="s"><div class="wrap">{hd("Kome je namenjena", "Za sve kojima treba sajt, a ne još jedan mesečni račun", "", True)}
<div class="g3">{card("shop", "Male radnje i zanatlije", "Cvećara, frizer, majstor. Sajt sa ponudom i porudžbinama, bez plaćanja klasičnog hostinga.")}{card("cap", "Škole i nastavnici", "Svaki učenik objavi svoj sajt sa svog računara i vidi ga na pravoj adresi, za jedan čas.")}{card("code", "Oni koji prave sajtove", "Statički HTML, CSS i JavaScript, uz forme i podatke bez posebnog servera i baze.")}</div></div></section>
<section class="s alt"><div class="wrap">{hd("Zašto Moba", "Tvoj sajt ostaje tvoj", "", True)}
<div class="g3">{card("pc", "Sve je kod tebe", "Sajt, ključ, poruke i podaci su na tvom računaru. Kapija prenosi i čuva proverenu kopiju, a poruke čuva samo šifrovane, za tvoj ključ.")}{card("gate", "Radi i kad si ugašen", "Komšije u mreži i kapija prikazuju sajt dok ti je računar ugašen. Poruke i rezervacije te čekaju šifrovane.")}{card("eye", "Poštuje posetioce", "Statistika bez kolačića i bez pamćenja adresa. Ni Moba ni kapija ne prate tvoje posetioce.")}</div></div></section>
<section class="s" id="mapa" hidden data-skriveno><div class="wrap">{hd("Mreža", "Gde su komšije", "Gradovi u kojima rade računari sa Mobom. Vidi se samo grad koji je vlasnik sam izabrao.", True)}<div class="map"><img src="{{ROOT}}img/mapa.svg?v={VER}" width="749" height="630" alt="" loading="lazy"><div class="dots"></div></div><p class="map-more" data-more="I još: "></p></div></section>
{band("Budi online već danas!", "Preuzmi program, otvori nalog i objavi sajt. Moba je besplatna do 31. decembra 2027.", "Preuzmi Mobu")}'''),
 "en": ("Moba: your website online, straight from your own computer",
  "Publish a website from your own computer in three clicks, at your-site.mobaweb.rs. No hosting plan, no server of your own and nothing to configure.",
  f'''<section class="hero"><div class="wrap"><div class="txt">
<div class="pill"><b><em>your-site</em>.{DOMAIN}</b>Publish your site in three clicks!</div>
<h1>Your website online, straight from your computer.</h1>
<p class="lead">Moba publishes a folder on your computer as a real website, with its own address and HTTPS. The cost is minimal, there is nothing to configure, and the site stays up when your computer is off.</p>
<div class="cta"><a class="btn anon-only" href="{{ACCESS}}#preuzimanje">Download Moba</a><a class="btn signed-only" href="/nalog/">My account</a><a class="btn demo" href="/_moba/demo/moba/" target="_blank" rel="noopener">Try the demo</a><a class="btn ghost" href="{{HOW}}">How it works</a></div>
</div><div class="viz"><canvas id="net" aria-hidden="true"></canvas><div class="legend"><span><i style="background:#1f6fe5;box-shadow:0 0 0 2px #fff"></i>the gateway</span><span><i style="background:#0f1a3c;box-shadow:0 0 0 2px #8fb8ff"></i>computers in the network</span><span><i style="background:#8fb8ff"></i>site copies go to neighbours</span><span><i style="background:#6fe0c0"></i>visits to sites</span></div></div></div></section>
<section class="counters" hidden aria-label="Moba in numbers"><div class="wrap"><div>
<div class="cnt"><div class="ic">{ic("globe")}</div><div><b data-count="sites">–</b><span>published websites</span></div></div>
<div class="cnt"><div class="ic">{ic("pc")}</div><div><b data-count="nodes">–</b><span>computers in the network</span></div></div>
<div class="cnt"><div class="ic">{ic("eye")}</div><div><b data-count="views">–</b><span>pages shown to visitors</span></div></div>
</div></div></section>
<section class="s"><div class="wrap">{hd("Three clicks", "From a folder on your disk to a site on the internet", "You rent no hosting, use no FTP and do not touch your router. Moba works over an ordinary home connection.", True)}
<div class="g3"><div class="card step"><div class="n">1</div><h3>Choose the site folder</h3><p>A plain folder that contains index.html. The site stays with you, on your own disk.</p></div>
<div class="card step"><div class="n">2</div><h3>Click “Publish”</h3><p>Moba packs the site, signs it with your key and sends it to the network.</p></div>
<div class="card step"><div class="n">3</div><h3>Pick a name</h3><p>The site is live at name.{DOMAIN} right away, with HTTPS. Names go to whoever claims them first.</p></div></div></div></section>
<section class="s alt"><div class="wrap"><div class="g2"><div>{hd("One program", "Everything is done from one panel on your computer")}
<ul class="ck"><li>Publishing with checks and history, on your name or your own domain</li><li>Messages from contact forms, encrypted with your key</li><li>Orders with a tracking code and appointment bookings</li><li>Products, price lists and galleries without a separate database</li><li>Visit statistics without cookies</li><li>Backup and a recovery key</li></ul>
<a class="btn line" href="{{FEAT}}">All features</a> <a class="btn line" href="/_moba/demo/moba/" target="_blank" rel="noopener">Try the panel in the demo</a></div>{shot("The Moba panel with sample data: visits today, new messages, bookings and copies at neighbours", True)}</div></div></section>
<section class="s"><div class="wrap">{hd("Who it is for", "For anyone who needs a website, not another monthly bill", "", True)}
<div class="g3">{card("shop", "Small shops and trades", "A florist, a hairdresser, a repairman. A site with an offer and orders, without paying for classic hosting.")}{card("cap", "Schools and teachers", "Each pupil publishes a site from their own computer and sees it at a real address within one lesson.")}{card("code", "People who build websites", "Static HTML, CSS and JavaScript, plus forms and data without a separate server or database.")}</div></div></section>
<section class="s alt"><div class="wrap">{hd("Why Moba", "Your site stays yours", "", True)}
<div class="g3">{card("pc", "Everything stays with you", "The site, key, messages and data are on your computer. The gateway carries and keeps a verified copy, and keeps messages only encrypted, for your key.")}{card("gate", "Works while you are offline", "Neighbours in the network and the gateway show the site while your computer is off. Messages and bookings wait for you, encrypted.")}{card("eye", "Respects your visitors", "Statistics without cookies and without storing addresses. Neither Moba nor the gateway tracks your visitors.")}</div></div></section>
<section class="s" id="mapa" hidden data-skriveno><div class="wrap">{hd("The network", "Where the neighbours are", "Cities where computers running Moba are. Only the city chosen by the owner is shown.", True)}<div class="map"><img src="{{ROOT}}img/mapa.svg?v={VER}" width="749" height="630" alt="" loading="lazy"><div class="dots"></div></div><p class="map-more" data-more="And also: "></p></div></section>
{band("Get online today!", "Download the program, open an account and publish your site. Moba is free until 31 December 2027.", "Download Moba")}'''),
}
# ------------------------------------------------------------------ HOW
def flow(a, b, c, n):
    return f'<div class="flow"><div class="box"><b>{a[0]}</b><span>{a[1]}</span></div><div class="ar">→</div><div class="box g"><b>{b[0]}</b><span>{b[1]}</span></div><div class="ar">→</div><div class="box"><b>{c[0]}</b><span>{c[1]}</span></div></div><div class="flow-n">{n}</div>'
def faq(items): return "".join(f"<details><summary>{q}</summary><p>{a}</p></details>" for q, a in items)
C["how"] = {
 "sr": ("Kako radi Moba", "Kako sajt sa tvog računara stiže do posetilaca i zašto radi i kad je računar ugašen.",
  phero("Kako radi", "Tvoj računar objavljuje sajt, kapija ga proveri, čuva i prikazuje posetiocima, a drugi računari u mreži pomažu da stigne do njih.") +
  f'''<section class="s"><div class="wrap">{hd("Put sajta", "Od tvog računara do posetilaca", "", True)}{flow(("Tvoj računar", "Moba spakuje i potpiše sajt"), ("Kapija " + MAIN, "proveri, čuva kopiju, daje adresu i HTTPS"), ("Posetioci", "otvaraju običan sajt"), "<b>Kopije.</b> Kapija uvek čuva celu proverenu kopiju poslednje objave, a i drugi računari sa Mobom (komšije) čuvaju kopiju tvog javnog sajta. Zato stranice stižu do posetilaca i kad je tvoj računar ugašen.")}</div></section>
<section class="s alt"><div class="wrap">{hd("Sigurnost", "Zašto je ovo bezbedno")}<div class="g3">{card("gate", "Veza ide od tebe ka kapiji", "Moba sama otvara vezu ka kapiji. Zato ne podešavaš ruter i ne treba ti stalna IP adresa.")}{card("lock", "Svaka verzija je potpisana", "Ključ postoji samo na tvom računaru. Kapija odbacuje svaku stranicu koja se ne poklapa sa potpisom.")}{card("pc", "Komšije čuvaju kopiju", "Tvoj računar čuva tuđe sajtove, a tuđi čuvaju tvoj. Koliko prostora daješ, biraš sam.")}</div></div></section>
<section class="s"><div class="wrap">{hd("Zašto „moba“", "Stari običaj, nova mreža", "Kad neko zida kuću ili kosi livadu, komšije dođu da pomognu. Sutra on pomaže njima. Tako radi i ova mreža.")}</div></section>
<section class="s alt"><div class="wrap">{hd("Pitanja", "Šta ljudi najčešće pitaju")}{faq([
 ("Šta ako mi je računar ugašen?", "Sajt i dalje radi, u poslednjoj objavljenoj verziji. Stranice šalje neki od računara koji čuvaju tvoju kopiju ili sama kapija, koja uvek ima celu kopiju. Poruke sa formi čekaju te šifrovane i stižu čim upališ računar."),
 ("Da li je Moba P2P mreža?", "Delom. Sajt se pravi i objavljuje sa tvog računara, a računari korisnika čuvaju kopije tuđih javnih sajtova i šalju ih posetiocima. Ali svaka poseta ide preko kapije, koja proverava svaki fajl i čuva celu kopiju svakog sajta. Tačnije je reći da je Moba mreža sa centralnom kapijom, kojoj komšije pomažu. Ako kapija ne radi, sajtovi se ne vide dok je ne vratimo."),
 ("Može li neko da izmeni moj sajt dok ga čuva?", "Ne može neprimećeno. Svaka verzija je potpisana ključem koji postoji samo na tvom računaru, a kapija proverava svaku stranicu pre nego što je pošalje posetiocu."),
 ("Mogu li da vidim kod Mobe?", f'Možeš. Ceo kod Mobe i kapije je javan, <a href="{REPO}" rel="noopener">na GitHub-u</a>. Svako može da pročita šta Moba radi, a iz istog koda dobija isti program kao na stranici Preuzimanje, bajt po bajt. Licenca je <a href="{LIC}" rel="noopener">FSL-1.1-ALv2</a>: kod smeš da čitaš, menjaš i koristiš za sebe, svoju firmu ili školu. Ne smeš samo da od njega napraviš konkurentsku uslugu. Svaka verzija posle dve godine prelazi na Apache 2.0.'),
 ("Da li Google vidi ovakav sajt?", "Vidi ga kao svaki drugi. Posetilac i pretraživač dobijaju običnu stranicu preko HTTPS-a, bez instaliranja ičega."),
 ("Šta moj računar čuva za druge?", "Samo javne stranice tuđih sajtova, u prostoru koji sam odrediš. Tuđe poruke i privatni podaci ne stižu do tebe. Čuvanje možeš da isključiš jednim klikom."),
 ("Koje sajtove Moba može da objavi?", "Statičke: HTML, CSS, JavaScript i slike. Forme i podaci su ugrađeni. Sajtovi kojima treba PHP ili sopstvena baza na serveru nisu za Mobu."),
 ("Šta ako izgubim računar?", "Zato postoji rezervna kopija. U njoj je ključ sajta, pa na novom računaru nastavljaš pod istim imenom. Bez kopije ime ne može da se povrati, pa je napravi čim objaviš sajt.")])}</div></section>
{band("Budi online već danas!", "Moba je besplatna do 31. decembra 2027. Sajt do 25 MB, bez naplate i bez kartice.", "Preuzmi Mobu")}'''),
 "en": ("How Moba works", "How a site on your own computer reaches visitors, and why it stays up when the computer is off.",
  phero("How it works", "Your computer publishes the site, the gateway checks it, keeps it and shows it to visitors, and other computers in the network help it reach them.") +
  f'''<section class="s"><div class="wrap">{hd("The path", "From your computer to your visitors", "", True)}{flow(("Your computer", "Moba packs and signs the site"), ("The " + MAIN + " gateway", "checks it, keeps a copy, provides the address and HTTPS"), ("Visitors", "open an ordinary website"), "<b>Copies.</b> The gateway always keeps a whole verified copy of your latest publication, and other computers running Moba (neighbours) keep a copy of your public site too. That is why pages reach visitors even when your computer is off.")}</div></section>
<section class="s alt"><div class="wrap">{hd("Security", "Why this is safe")}<div class="g3">{card("gate", "The connection goes from you to the gateway", "Moba opens the connection to the gateway by itself. You do not configure your router and you do not need a fixed IP address.")}{card("lock", "Every version is signed", "The key exists only on your computer. The gateway rejects any page that does not match the signature.")}{card("pc", "Neighbours keep a copy", "Your computer keeps other people's sites and theirs keep yours. You decide how much space you give.")}</div></div></section>
<section class="s"><div class="wrap">{hd("Why “moba”", "An old custom, a new network", "In Serbian villages, a moba is when neighbours come to help someone build a house or mow a meadow. The next day he helps them. This network works the same way.")}</div></section>
<section class="s alt"><div class="wrap">{hd("Questions", "What people ask most often")}{faq([
 ("What if my computer is switched off?", "The site keeps working, in its last published version. Pages are sent by one of the computers that keep your copy, or by the gateway itself, which always has a whole copy. Form messages wait for you encrypted and arrive as soon as you switch the computer on."),
 ("Is Moba a P2P network?", "In part. The site is made and published from your computer, and users' computers keep copies of other people's public sites and send them to visitors. But every visit goes through the gateway, which checks every file and keeps a whole copy of every site. It is more accurate to call Moba a network with a central gateway that neighbours help. If the gateway is down, sites cannot be seen until we bring it back."),
 ("Can someone change my site while keeping it?", "Not without being caught. Every version is signed with a key that exists only on your computer, and the gateway checks each page before sending it to a visitor."),
 ("Can I see Moba's code?", f'Yes. All of the code of Moba and the gateway is public, <a href="{REPO}" rel="noopener">on GitHub</a>. Anyone can read what Moba does, and the same code gives the same program as on the Download page, byte for byte. The license is <a href="{LIC}" rel="noopener">FSL-1.1-ALv2</a>: you may read, change and use the code for yourself, your company or your school. The only thing you may not do is build a competing service from it. Every version becomes Apache 2.0 after two years.'),
 ("Does Google see a site like this?", "Like any other site. Visitors and search engines get an ordinary page over HTTPS, with nothing to install."),
 ("What does my computer keep for others?", "Only the public pages of other sites, within the space you set. Other people's messages and private data never reach you. You can turn this off with one click."),
 ("Which sites can Moba publish?", "Static ones: HTML, CSS, JavaScript and images. Forms and data are built in. Sites that need PHP or their own server-side database are not a fit for Moba."),
 ("What if I lose my computer?", "That is what the backup is for. It holds the site key, so you continue under the same name on a new computer. Without a backup the name cannot be recovered, so make one as soon as you publish.")])}</div></section>
{band("Get online today!", "Moba is free until 31 December 2027. A site of up to 25 MB, no payment and no card.", "Download Moba")}'''),
}
# ------------------------------------------------------------------ FEATURES
C["feat"] = {
 "sr": ("Mogućnosti Mobe", "Provera i istorija objava, sopstveni domen, forme, porudžbine sa kodom, rezervacije termina, privatni sajtovi, statistika bez kolačića i ključ za oporavak, u jednom programu.",
  phero("Mogućnosti", "Sve što malom sajtu treba, u jednom programu na tvom računaru. Ništa od ovoga ne tražiš od trećih servisa i ništa posebno ne plaćaš.") +
  f'''<section class="s"><div class="wrap">{hd("Objava", "Objavljuješ bez straha od greške", "Moba pazi na sajt pre nego što ga vide drugi, a svaku verziju čuva da je vratiš.")}
<div class="g3">{card("search", "Provera pre objave", "Moba pronađe slike i linkove koji ne postoje, razliku u velikim i malim slovima i tajne ključeve zaboravljene u fajlovima. Pre objave te pita, umesto da grešku vide posetioci.")}{card("eye", "Pregled i link za klijenta", "Pogledaj sajt pre objave, ili pošalji klijentu privremeni link koji važi do 14 dana. Pretraživači ga ne vide, a ugasiš ga jednim klikom.")}{card("undo", "Istorija i vraćanje", "Poslednjih 20 objava ostaje sačuvano, sa spiskom šta je promenjeno. Pogrešna izmena se vraća jednim klikom.")}{card("clock", "Sama objavi", "Moba objavi sajt posle svake izmene u folderu, ili u tačno zadato vreme, čak i kad ti je računar tada ugašen.")}{card("img", "Slike spremne za telefone", "Prevelike fotografije se pri objavi smanje, a telefoni dobiju manju verziju slike. GPS lokacija iz fotografije se ne objavljuje. Originali u folderu ostaju netaknuti.")}{card("globe", "Sopstveni domen", "Pored adrese ime." + DOMAIN + ", sajt radi i na tvom domenu, npr. tvojdomen.rs, sa HTTPS-om koji se pravi sam. Moba proveri podešavanje i kaže šta fali.")}</div></div></section>
<section class="s alt"><div class="wrap">{hd("Posao", "Poruke, porudžbine i termini bez posebnog servera", "Sve stiže u panel na tvom računaru. Dok je ugašen, kapija čuva poruke šifrovane za tvoj ključ i kasnije ne može da ih otvori.")}
<div class="g3">{card("mail", "Kontakt forme", "Postojeće forme na sajtu Moba pronađe i poveže jednim klikom, bez menjanja tvog HTML-a. Poruke su šifrovane tvojim ključem.")}{card("pen", "Uređivač formi", "Složi formu od polja (tekst, telefon, datum, padajući izbor) i dobij gotovu stranicu ili HTML za svoju stranicu. Bez programiranja.")}{card("cart", "Porudžbine sa kodom", "Kupac posle porudžbine dobije kod i sam proverava status: primljeno, u pripremi, spremno, poslato. Ti status menjaš u panelu, a kupac po želji dobija mejl.")}{card("cal", "Rezervacije termina", "Posetioci biraju slobodan termin u tvom radnom vremenu. Isti termin ne mogu da zauzmu dvojica, potvrda i podsetnik dan ranije stižu mejlom, a otkazuje se kodom.")}{card("db", "Podaci za sajt", "Ponuda, cenovnik, galerija, recenzije. Uređuješ ih u panelu ili uvoziš iz Excel-a, a sajt ih prikazuje i kad si ugašen.")}{card("bell", "Obaveštenja, bez spama", "Nova poruka se javi pored sata i mejlom. Botovi se zaustavljaju na kapiji, a poruke sa rečima koje izabereš idu u Neželjeno.")}</div></div></section>
<section class="s"><div class="wrap"><div class="g2"><div>{hd("Pristup i statistika", "Ti biraš ko vidi sajt i koliko dugo")}
<div class="list-cards">{card("lock", "Privatan sajt", "Sajt za porodicu, razred ili tim: posetioci upisuju lozinku ili dobiju link za ulaz koji ističe. Lozinka ne napušta tvoj računar.")}{card("hour", "Stranica koja ističe", "Akcija do petka ili prijave do roka: stranica sama nestane u zadato vreme. Može i ceo sajt.")}{card("chart", "Statistika bez praćenja", "Posete po danima, najčitanije stranice i odakle ljudi dolaze. Bez kolačića i bez pamćenja adresa posetilaca.")}</div></div>{shot("Statistika u Mobi: posete u poslednjih 30 dana, sa probnim podacima", img="statistika")}</div></div></section>
<section class="s alt"><div class="wrap">{hd("Sigurnost", "Sajt ne zavisi od jednog računara")}
<div class="g3">{card("key", "Rezervna kopija", "Jedan fajl pod lozinkom, sa ključem, podacima i porukama. Sa njim seliš sajt na drugi računar za minut.")}{card("shield", "Ključ za oporavak", "Ključ od devet grupa slova i brojeva, odštampan i ostavljen u fioci, ili u tri dela: papir, telefon i nalog, od kojih bilo koja dva vraćaju sajt. Ako računar otkaže, a kopije nema, sa njim na novom računaru vraćaš sajt, poruke i podatke.")}{card("user", "Prijava na panel", "Ako računar koristi još neko: lozinka, po želji i kod iz aplikacije na telefonu. Panel se sam zaključa kad odeš.")}</div>
<p class="note" style="margin-top:24px"><b>Kopija i u oblaku, za odobrene naloge.</b> Kapija jednom nedeljno čuva cele sajtove odobrenih naloga u šifrovanoj kopiji u oblaku, pa se sajt vraća i ako bi stradali i tvoj računar i server. Sajt u probnom periodu ulazi u tu kopiju kad operater odobri nalog. Do tada ga čuvaju tvoj računar, kapija i komšije, samo ne i kopija u oblaku.</p></div></section>
<section class="s"><div class="wrap"><div class="g2">{shot("Panel programa Moba sa probnim podacima: posete danas, nove poruke, termini i kopije kod komšija")}<div>{hd("Panel", "Ovako izgleda Moba na tvom računaru", "Panel se otvara u pretraživaču i vidiš ga samo ti. Na slici su probni podaci.")}
<ul class="ck"><li>Na početnoj: posete danas, nove poruke, predstojeći termini i kopije kod komšija</li><li>Kartice za sajt, domen, statistiku, poruke, forme, rezervacije i podatke</li><li>Na srpskom i engleskom</li><li>Za one koji prave sajtove: objava iz komandne linije i posle svakog git commit-a</li></ul><a class="btn line" href="{{GUIDE}}">Pročitaj uputstvo</a> <a class="btn line" href="/_moba/demo/" target="_blank" rel="noopener">Isprobaj demo</a></div></div></div></section>
{band("Budi online već danas!", "Preuzmi program, otvori nalog i objavi sajt.", "Preuzmi Mobu")}'''),
 "en": ("Moba features", "Publishing checks and history, your own domain, forms, orders with a code, appointment bookings, private sites, cookie-free statistics and a recovery key, in one program.",
  phero("Features", "Everything a small site needs, in one program on your computer. None of it depends on third-party services and none of it costs extra.") +
  f'''<section class="s"><div class="wrap">{hd("Publishing", "Publish without fear of mistakes", "Moba checks the site before anyone else sees it, and keeps every version so you can go back.")}
<div class="g3">{card("search", "Checks before publishing", "Moba finds missing images and links, upper and lower case mismatches and secret keys left in files. It asks you first, instead of letting visitors find the mistake.")}{card("eye", "Preview and a link for your client", "See the site before publishing, or send a client a temporary link that works for up to 14 days. Search engines do not see it, and one click turns it off.")}{card("undo", "History and rollback", "The last 20 publications are kept, with a list of what changed. A wrong change is undone with one click.")}{card("clock", "Publishes by itself", "Moba publishes after every change in the folder, or at an exact time you set, even if your computer is off by then.")}{card("img", "Images ready for phones", "Oversized photos are shrunk when published, and phones get a smaller version. GPS location from photos is never published. The originals in your folder stay untouched.")}{card("globe", "Your own domain", "Besides name." + DOMAIN + ", the site works on your own domain, e.g. yourdomain.com, with HTTPS set up automatically. Moba checks the setup and tells you what is missing.")}</div></div></section>
<section class="s alt"><div class="wrap">{hd("Business", "Messages, orders and appointments without a separate server", "Everything arrives in the panel on your computer. While it is off, the gateway keeps messages encrypted for your key and cannot open them later.")}
<div class="g3">{card("mail", "Contact forms", "Moba finds the forms already on your site and connects them with one click, without changing your HTML. Messages are encrypted with your key.")}{card("pen", "Form editor", "Build a form from fields (text, phone, date, drop-down) and get a ready page or HTML for your own page. No programming.")}{card("cart", "Orders with a code", "After ordering, the customer gets a code and checks the status: received, in preparation, ready, shipped. You change the status in the panel, and the customer can get an email.")}{card("cal", "Appointment bookings", "Visitors pick a free slot within your working hours. Two people cannot take the same slot, the confirmation and a reminder a day before arrive by email, and a code cancels it.")}{card("db", "Site data", "Products, price lists, galleries, reviews. Edit them in the panel or import from Excel, and the site shows them even when you are offline.")}{card("bell", "Notifications, without spam", "A new message shows up next to the clock and by email. Bots are stopped at the gateway, and messages with words you choose go to Spam.")}</div></div></section>
<section class="s"><div class="wrap"><div class="g2"><div>{hd("Access and statistics", "You decide who sees the site and for how long")}
<div class="list-cards">{card("lock", "Private site", "A site for your family, class or team: visitors enter a password or get an entry link that expires. The password never leaves your computer.")}{card("hour", "Pages that expire", "A sale until Friday or sign-ups until a deadline: the page disappears by itself at the set time. The whole site can, too.")}{card("chart", "Statistics without tracking", "Visits per day, most read pages and where people come from. No cookies and no visitor addresses stored.")}</div></div>{shot("Statistics in Moba: visits over the last 30 days, with sample data", True, img="statistika")}</div></div></section>
<section class="s alt"><div class="wrap">{hd("Safety", "Your site does not depend on one computer")}
<div class="g3">{card("key", "Backup", "One password-protected file with the key, data and messages. It moves your site to another computer in a minute.")}{card("shield", "Recovery key", "A key of nine groups of letters and digits, printed and kept in a drawer, or in three parts: paper, phone and account, any two of which bring the site back. If your computer fails and there is no backup, it restores the site, messages and data on a new computer.")}{card("user", "Panel login", "If someone else uses the computer: a password and, if you like, a code from an app on your phone. The panel locks itself when you step away.")}</div>
<p class="note" style="margin-top:24px"><b>A copy in the cloud too, for approved accounts.</b> Once a week the gateway keeps whole sites of approved accounts in an encrypted copy in the cloud, so a site comes back even if both your computer and the server were lost. A site on trial joins that copy when the operator approves the account. Until then it is kept by your computer, the gateway and your neighbours, just not in the cloud copy.</p></div></section>
<section class="s"><div class="wrap"><div class="g2">{shot("The Moba panel with sample data: visits today, new messages, bookings and copies at neighbours", True)}<div>{hd("The panel", "This is Moba on your computer", "The panel opens in your browser and only you can see it. The picture shows sample data.")}
<ul class="ck"><li>On the home page: visits today, new messages, upcoming bookings and copies at neighbours</li><li>Tabs for the site, domain, statistics, messages, forms, bookings and data</li><li>In Serbian and English</li><li>For people who build websites: publish from the command line and after every git commit</li></ul><a class="btn line" href="{{GUIDE}}">Read the guide</a> <a class="btn line" href="/_moba/demo/" target="_blank" rel="noopener">Try the demo</a></div></div></div></section>
{band("Get online today!", "Download the program, open an account and publish your site.", "Download Moba")}'''),
}
# ------------------------------------------------------------------ GUIDE
FORM = html.escape('''<form action="_forms/kontakt" method="post">
  <input name="ime" required>
  <input name="email" type="email">
  <textarea name="poruka"></textarea>
  <input name="_gotcha" style="display:none" tabindex="-1" autocomplete="off">
  <button>Pošalji</button>
</form>
<script src="_forma.js" defer></script>''')
DATA = html.escape('''<div id="ponuda"></div>
<script>
fetch('_data/proizvodi').then(r => r.json()).then(items => {
  items.forEach(p => {
    const d = document.createElement('div');
    d.textContent = p.naziv + ', ' + p.cena + ' din';
    document.getElementById('ponuda').appendChild(d);
  });
});
</script>''')
FORM_EN = html.escape('''<form action="_forms/contact" method="post">
  <input name="name" required>
  <input name="email" type="email">
  <textarea name="message"></textarea>
  <input name="_gotcha" style="display:none" tabindex="-1" autocomplete="off">
  <button>Send</button>
</form>
<script src="_forma.js" defer></script>''')
DATA_EN = html.escape('''<div id="offer"></div>
<script>
fetch('_data/products').then(r => r.json()).then(items => {
  items.forEach(p => {
    const d = document.createElement('div');
    d.textContent = p.name + ', ' + p.price;
    document.getElementById('offer').appendChild(d);
  });
});
</script>''')
C["guide"] = {
 "sr": ("Uputstvo za Mobu", "Od foldera na disku do sajta sa formom i ponudom, korak po korak.",
  phero("Uputstvo", "Od foldera na disku do sajta sa formom i ponudom.") + f'''<section class="s"><div class="wrap">{hd("Korak po korak", "Od foldera do sajta sa formom i ponudom")}</div><div class="wrap doc"><div class="prose">
<h2>Objavi sajt</h2><ol><li>Pokreni Mobu. Panel se otvara na adresi <code>http://127.0.0.1:7777</code>, a vidiš ga samo ti.</li><li>Na početnoj otvori nalog: klikni „Nastavi preko Google-a“ ili „Nastavi preko GitHub-a“, ili upiši mejl i lozinku i potvrdi mejl linkom koji stigne. Bez toga kapija ne pušta objavu ni izbor imena.</li><li>Na kartici „Sajt“ klikni „Izaberi…“ i pokaži folder u kom je <code>index.html</code>.</li><li>Klikni „Objavi“. Posle svake izmene sajta klikni ponovo.</li><li>U delu „Izbor imena za sajt (poddomen)“ upiši ime (mala slova, cifre i crtica) i klikni „Zauzmi“.</li></ol>
<p>Moba radi dok je ikonica pored sata. Desni klik na nju nudi „Pokreni sa Windowsom“, pa se sama pali kad upališ računar.</p>
<h2>Kontakt forma</h2><p>Ako sajt već ima formu, otvori tab „Podaci“. U kartici „Predlozi sa sajta“ Moba je pokaže sa svim poljima, a ti klikneš „Poveži kao poruke“. HTML ne menjaš. Poruke stižu u tab „Poruke i mejl“.</p><p>Za novu formu dovoljno je ovo:</p><pre><code>{FORM}</code></pre>
<p>Skriveno polje <code>_gotcha</code> zaustavlja robote. Poruke su šifrovane tvojim ključem i čekaju te i kad je računar ugašen. Sa redom <code>_forma.js</code> poruka se šifruje već u pregledaču posetioca, pa je ni kapija ne vidi; bez njega forma radi isto.</p>
<h2>Podaci: ponuda, cenovnik, recenzije</h2><p>U tabu „Podaci“ klikni „Nova kolekcija“ i izaberi šablon (Proizvodi, Galerija, Cenovnik, Recenzije, Porudžbine) ili uvezi Excel, CSV ili JSON fajl. Dugme „HTML za sajt“ daje gotov kod koji nalepiš na stranicu.</p>
<ul><li><b>Javno.</b> Uređuješ ti, vide svi. Za ponudu i cenovnik.</li><li><b>Privatno.</b> Posetioci šalju, vidiš samo ti. Za porudžbine i rezervacije.</li><li><b>Uz odobrenje.</b> Posetioci šalju, a na sajtu se pojavi kad odobriš. Za recenzije.</li></ul><pre><code>{DATA}</code></pre><p>Svaka izmena podataka objavi se sama za par sekundi.</p>
<h2>Obaveštenje mejlom</h2><p>U tabu „Poruke i mejl“ upiši podatke svog mejl naloga i uključi obaveštenje. Za Gmail: server <code>smtp.gmail.com</code>, port 587, a umesto lozinke „App password“ iz Google naloga.</p>
<h2>Rezervna kopija</h2><p>U tabu „Ovaj računar“, na kartici „Rezervna kopija“, upiši lozinku i klikni „Preuzmi rezervnu kopiju“. Dobijaš jedan fajl sa ključem sajta, podacima i porukama. Čuvaj ga van računara, na USB-u ili u oblaku.</p>
<h2>Vraćanje sajta na novom računaru</h2><p>Instaliraj Mobu i na prvom ekranu klikni „Vrati sajt sa drugog računara“ (isto dugme je uvek i u tabu „Ovaj računar“). Izaberi fajl rezervne kopije i upiši njenu lozinku, ili upiši ključ za oporavak (kod ključa u tri dela, bilo koja dva dela). Moba se sama ponovo pokrene sa vraćenim sajtom, a nalog na mobaweb.net ostaje povezan, bez nove prijave.</p>
<p class="note">Ključ postoji samo na tvom računaru. Bez rezervne kopije niko ne može da vrati ime sajta ako računar otkaže, a zaboravljena lozinka kopije ne može da se povrati.</p>
<h2>Uklanjanje sajta</h2><p>Dugme „Ukloni sajt sa mreže“ na kartici „Sajt“ briše kopije na kapiji i kod komšija. Fajlovi, podaci i ime ostaju kod tebe, pa sajt možeš ponovo da objaviš.</p>
<h2>Na šta da paziš u sajtu</h2><ul><li>Folder mora da ima <code>index.html</code>.</li><li>Folder <code>_data</code> je rezervisan za podatke iz panela.</li><li>Tekst koji šalju posetioci prikazuj sa <code>textContent</code>, ne sa <code>innerHTML</code>.</li><li>Sajt može da ima do 25 MB (vidi <a href="{{PRICE}}">cene i ograničenja</a>).</li></ul>
</div></div></section>'''),
 "en": ("Moba guide", "From a folder on your disk to a site with a form and a product list, step by step.",
  phero("Guide", "From a folder on your disk to a site with a form and a product list.") + f'''<section class="s"><div class="wrap">{hd("Step by step", "From a folder to a site with a form and products")}</div><div class="wrap doc"><div class="prose">
<h2>Publish a site</h2><ol><li>Start Moba. The panel opens at <code>http://127.0.0.1:7777</code> and only you can see it.</li><li>On the home page open an account: click “Continue with Google” or “Continue with GitHub”, or enter your e-mail and a password and confirm the e-mail with the link you receive. Until then the gateway does not allow publishing or choosing a name.</li><li>On the “Site” tab click “Browse…” and select the folder that contains <code>index.html</code>.</li><li>Click “Publish”. Click it again after every change to the site.</li><li>In the “Choosing a site name (subdomain)” card type a name (lowercase letters, digits and hyphens) and click “Claim”. To switch the panel to English, click EN in its top right corner.</li></ol>
<p>Moba is running while its icon is next to the clock. Right-click it and choose “Pokreni sa Windowsom” (Start with Windows) to start it together with Windows.</p>
<h2>Contact form</h2><p>If the site already has a form, open the “Data” tab. The “Suggestions from your site” card lists it with all its fields; click “Connect as messages”. You do not change the HTML. Messages arrive in the “Messages and email” tab.</p><p>For a new form this is enough:</p><pre><code>{FORM_EN}</code></pre>
<p>The hidden <code>_gotcha</code> field stops robots. Messages are encrypted with your key and wait for you while the computer is off. With the <code>_forma.js</code> line the message is encrypted already in the visitor’s browser, so not even the gateway sees it; without it the form works the same.</p>
<h2>Data: products, price lists, reviews</h2><p>On the “Data” tab click “New collection” and choose a template, or import an Excel, CSV or JSON file. The “HTML for the site” button gives ready-made code to paste into a page.</p>
<ul><li><b>Public.</b> You edit, everyone sees. For products and price lists.</li><li><b>Private.</b> Visitors send, only you see. For orders and bookings.</li><li><b>Moderated.</b> Visitors send, and it appears on the site once you approve. For reviews.</li></ul><pre><code>{DATA_EN}</code></pre><p>Every change to the data is published by itself within a few seconds.</p>
<h2>Email notification</h2><p>On the “Messages and email” tab enter your mail account details and turn the notification on. For Gmail: server <code>smtp.gmail.com</code>, port 587, and an “App password” from your Google account instead of your password.</p>
<h2>Backup</h2><p>On the “This computer” tab, on the “Backup” card, type a password and click “Download backup”. You get one file with the site key, data and messages. Keep it away from the computer, on a USB stick or in the cloud.</p>
<h2>Restoring the site on a new computer</h2><p>Install Moba and on the first screen click “Restore a site from another computer” (the same button is always on the “This computer” tab). Choose the backup file and type its password, or enter the recovery key (with a key in three parts, any two parts). Moba restarts by itself with the restored site, and the account on mobaweb.net stays linked, without a new login.</p>
<p class="note">The key exists only on your computer. Without a backup nobody can restore the site name if the computer fails, and a forgotten backup password cannot be recovered.</p>
<h2>Taking the site down</h2><p>The “Take the site off the network” button on the “Site” tab deletes the copies on the gateway and on neighbours. Your files, data and name stay with you, so you can publish again.</p>
<h2>Things to watch in your site</h2><ul><li>The folder must contain <code>index.html</code>.</li><li>The <code>_data</code> folder is reserved for data from the panel.</li><li>Show text sent by visitors with <code>textContent</code>, not <code>innerHTML</code>.</li><li>A site can be up to 25 MB (see <a href="{{PRICE}}">prices and limits</a>).</li></ul>
</div></div></section>'''),
}
# ------------------------------------------------------------------ ACCESS + CONTACT
def form(l):
    s = l == "sr"
    return f'''<form class="form" id="cf"><h3 style="margin-bottom:18px">{"Pošalji zahtev ili pitanje" if s else "Send a request or a question"}</h3>
<label>{"Šta ti treba" if s else "What do you need"}<select name="kind"><option value="access">{"Želim pristup Mobi" if s else "I want access to Moba"}</option><option value="question">{"Imam pitanje" if s else "I have a question"}</option><option value="abuse">{"Prijavljujem zloupotrebu (lažni ili štetni sajt)" if s else "Reporting abuse (a fake or harmful site)"}</option></select></label>
<label>{"Ime" if s else "Name"}<input name="name" maxlength="100" autocomplete="name" required></label>
<label>{"Mejl ili telefon" if s else "Email or phone"} <small>{"(da možemo da ti odgovorimo)" if s else "(so that we can reply)"}</small><input name="contact" maxlength="200" required></label>
<label>{"Željeno ime sajta" if s else "Wanted site name"} <small>{"(nije obavezno)" if s else "(optional)"}</small><input name="site" maxlength="60" placeholder="{"npr. cvecara-latica" if s else "e.g. my-flower-shop"}"></label>
<label>{"Poruka" if s else "Message"}<textarea name="message" maxlength="3000" placeholder="{"Kakav sajt želiš da objaviš ili šta te zanima" if s else "What kind of site you want to publish, or what you would like to know"}"></textarea></label>
<label class="hp" aria-hidden="true">Ne popunjavaj<input name="_gotcha" tabindex="-1" autocomplete="off"></label>
<button class="btn" type="submit">{"Pošalji" if s else "Send"}</button><div class="msg" role="status"></div></form>'''
OS_SR = [
 ("win", "Windows", "Windows 10 i 11, 64-bit, instalacija bez administratorske lozinke. <a href=\"{ROOT}preuzmi/Moba.exe\" download>Ili bez instalacije: Moba.exe</a>", "MobaSetup.exe", "Preuzmi za Windows"),
 ("mac", "macOS (Apple M1–M4)", "Mac sa Apple čipom, macOS 12 i noviji", "Moba-macos-apple.zip", "Preuzmi za Mac (Apple čip)"),
 ("mac", "macOS (Intel)", "stariji Mac sa Intel procesorom", "Moba-macos-intel.zip", "Preuzmi za Mac (Intel)"),
 ("lin", "Linux (x86-64)", "Ubuntu, Debian, Fedora i ostali, 64-bit", "moba-linux-x64", "Preuzmi za Linux"),
 ("lin", "Linux (ARM64)", "Raspberry Pi 4 i 5 i drugi ARM računari", "moba-linux-arm64", "Preuzmi za Linux ARM"),
]
OS_EN = [
 ("win", "Windows", "Windows 10 and 11, 64-bit, installs without an administrator password. <a href=\"{ROOT}preuzmi/Moba.exe\" download>Or without installing: Moba.exe</a>", "MobaSetup.exe", "Download for Windows"),
 ("mac", "macOS (Apple M1–M4)", "Mac with Apple silicon, macOS 12 or later", "Moba-macos-apple.zip", "Download for Mac (Apple silicon)"),
 ("mac", "macOS (Intel)", "older Mac with an Intel processor", "Moba-macos-intel.zip", "Download for Mac (Intel)"),
 ("lin", "Linux (x86-64)", "Ubuntu, Debian, Fedora and others, 64-bit", "moba-linux-x64", "Download for Linux"),
 ("lin", "Linux (ARM64)", "Raspberry Pi 4 and 5 and other ARM computers", "moba-linux-arm64", "Download for Linux ARM"),
]
def dl_cards(rows):
    out = []
    for os_, name, sub, f, btn in rows:
        out.append(f'<div class="dl" data-os="{os_}"><span class="dl-ic">{ic("os_" + os_)}</span><div class="dl-t"><b>{name}</b><span>{sub}</span></div><a class="btn" href="{{ROOT}}preuzmi/{f}" download>{btn}</a></div>')
    return '<div class="dls">' + "".join(out) + '</div>'

C["access"] = {
 "sr": ("Preuzmi Mobu", "Preuzmi program Moba za Windows, macOS ili Linux. Otvori nalog, potvrdi mejl i objavi sajt. Moba je besplatna do 31. decembra 2027.",
  phero("Preuzimanje", "Moba je jedan program: na Windowsu se instalira za par sekundi, na Macu se prevuče u Aplikacije, a na Linuxu se samo pokrene. Izaberi verziju za svoj računar, otvori nalog u programu i objavi sajt.") + f'''<section class="s" id="preuzimanje"><div class="wrap">{hd("Preuzimanje", "Izaberi svoj sistem", "Moba je u probnom radu: program se redovno dopunjuje, a panel ti javi kad stigne nova verzija.")}
{dl_cards(OS_SR)}
<p class="dl-note">Svaki fajl je oko 20 MB. Otisci (SHA-256) za proveru: <a href="{{ROOT}}preuzmi/moba-sha256.txt">moba-sha256.txt</a>. Kod je javan: <a href="{REPO}" rel="noopener">GitHub</a>, licenca <a href="{LIC}" rel="noopener">FSL-1.1-ALv2</a>. Ne znaš koji Mac imaš? Meni Apple → „About This Mac“: piše „Chip Apple M…“ ili „Processor Intel“.</p></div></section>
<section class="s alt" id="pokretanje"><div class="wrap">{hd("Prvo pokretanje", "Od preuzimanja do objave")}
<div class="g3">
<div class="card os"><div class="ic">{ic("os_win")}</div><h3>Windows</h3><ol><li>Pokreni preuzeti <code>MobaSetup.exe</code>. Ako se pojavi „Windows protected your PC“, klikni „More info“, pa „Run anyway“ (program još nema digitalni potpis).</li><li>U pretraživaču se otvori instalacija: „Pokreni sa Windowsom“ i prečica na radnoj površini su već izabrani. Klikni „Instaliraj“. Administratorska lozinka ne treba.</li><li>Pored sata se pojavi ikonica Mobe, a u pretraživaču panel. Mobu kasnije otvaraš iz Start menija, a uklanjaš u Podešavanja → Aplikacije.</li></ol></div>
<div class="card os"><div class="ic">{ic("os_mac")}</div><h3>macOS</h3><ol><li>Otvori preuzeti zip (dvoklik) i prevuci <b>Moba.app</b> u folder <b>Aplikacije</b> (Applications).</li><li>Otvori Mobu dvoklikom. Prvi put macOS kaže da ne može da proveri programera (program još nema Apple potpis): otvori <b>System Settings → Privacy &amp; Security</b>, dole klikni <b>„Open Anyway“</b> i potvrdi. Posle se otvara normalno.</li><li>Panel se otvori u pretraživaču (<code>http://127.0.0.1:7777</code>, dodaj ga u obeleživače). U panelu, Ovaj računar: „Pokreni Mobu sa računarom“; tu je i „Zatvori Mobu“.</li></ol></div>
<div class="card os"><div class="ic">{ic("os_lin")}</div><h3>Linux</h3><ol><li>U terminalu: <code>chmod +x moba-linux-x64</code> (ili <code>moba-linux-arm64</code>).</li><li>Pokreni: <code>./moba-linux-x64</code>. Panel se otvori u pretraživaču, ili ga otvori na <code>http://127.0.0.1:7777</code>.</li><li>U panelu, Ovaj računar: „Pokreni Mobu sa računarom“ (Moba se doda i u meni aplikacija). Računar bez ekrana (server): <code>./moba-linux-x64 linux-servis</code>.</li></ol></div>
</div>
<div class="g2" style="margin-top:28px;align-items:start"><div class="prose"><h3>Zatim, na svim sistemima</h3><ol><li><b>Otvori nalog:</b> na početnoj u panelu nastavi preko Google-a ili GitHub-a, ili upiši mejl i lozinku i potvrdi mejl linkom koji stigne.</li><li><b>Izaberi folder</b> sa sajtom (mora da ima <code>index.html</code>) i klikni „Objavi“.</li><li><b>Izaberi ime</b> sajta i klikni „Zauzmi“: sajt je na <code>ime.{DOMAIN}</code>.</li><li><b>Napravi rezervnu kopiju</b> ili odštampaj ključ za oporavak (kartica „Ovaj računar“).</li></ol><p>Detaljnije, sa formama, porudžbinama i podacima: <a href="{{GUIDE}}">uputstvo</a>.</p></div>
<div class="prose"><h3>Besplatno do 31. 12. 2027.</h3><ul><li>Moba je u probnom izdanju i besplatna je za sve do 31. decembra 2027, za sajt do 25 MB.</li><li>Na jednom nalogu: prva 2 sajta rade odmah, a do 5 sajtova uz odobrenje.</li><li>Ništa se ne naplaćuje automatski. Cenu za period posle toga objavljujemo najmanje 3 meseca ranije.</li><li>Sve o tome: <a href="{{PRICE}}">Cene i ograničenja</a>.</li></ul></div></div></div></section>
<section class="s" id="forma"><div class="wrap"><div class="g2" style="align-items:start"><div>{hd("Kontakt", "Pitanja i prijave")}<p class="lead-p">Zapelo je pri pokretanju, treba ti još sajtova, ili želiš da prijaviš lažan ili štetan sajt? Piši nam preko forme.</p></div>{form("sr")}</div></div></section>'''),
 "en": ("Download Moba", "Download the Moba program for Windows, macOS or Linux. Open an account, confirm your e-mail and publish your site. Moba is free until 31 December 2027.",
  phero("Download", "Moba is a single program: on Windows it installs in a few seconds, on a Mac you drag it to Applications, and on Linux it just runs. Pick the version for your computer, open an account in the program and publish your site.") + f'''<section class="s" id="preuzimanje"><div class="wrap">{hd("Download", "Choose your system", "Moba is in a trial run: the program is updated regularly, and the panel tells you when a new version is out.")}
{dl_cards(OS_EN)}
<p class="dl-note">Each file is about 20 MB. Checksums (SHA-256): <a href="{{ROOT}}preuzmi/moba-sha256.txt">moba-sha256.txt</a>. The code is public: <a href="{REPO}" rel="noopener">GitHub</a>, license <a href="{LIC}" rel="noopener">FSL-1.1-ALv2</a>. Not sure which Mac you have? Apple menu → “About This Mac”: it says “Chip Apple M…” or “Processor Intel”.</p></div></section>
<section class="s alt" id="pokretanje"><div class="wrap">{hd("First run", "From download to your site online")}
<div class="g3">
<div class="card os"><div class="ic">{ic("os_win")}</div><h3>Windows</h3><ol><li>Run the downloaded <code>MobaSetup.exe</code>. If “Windows protected your PC” appears, click “More info”, then “Run anyway” (the program has no digital signature yet).</li><li>The installation opens in your browser: “Start with Windows” and a desktop shortcut are already selected. Click “Install”. No administrator password is needed.</li><li>The Moba icon appears next to the clock and the panel opens in your browser. Later you open Moba from the Start menu, and remove it in Settings → Apps.</li></ol></div>
<div class="card os"><div class="ic">{ic("os_mac")}</div><h3>macOS</h3><ol><li>Open the downloaded zip (double-click) and drag <b>Moba.app</b> to the <b>Applications</b> folder.</li><li>Open Moba with a double-click. The first time macOS says it cannot verify the developer (the program has no Apple signature yet): open <b>System Settings → Privacy &amp; Security</b>, click <b>“Open Anyway”</b> near the bottom and confirm. After that it opens normally.</li><li>The panel opens in your browser (<code>http://127.0.0.1:7777</code>, bookmark it). In the panel, This computer: “Start Moba with the computer”; “Close Moba” is there too.</li></ol></div>
<div class="card os"><div class="ic">{ic("os_lin")}</div><h3>Linux</h3><ol><li>In a terminal: <code>chmod +x moba-linux-x64</code> (or <code>moba-linux-arm64</code>).</li><li>Run: <code>./moba-linux-x64</code>. The panel opens in your browser, or open <code>http://127.0.0.1:7777</code>.</li><li>In the panel, This computer: “Start Moba with the computer” (Moba is also added to the applications menu). A computer without a screen (server): <code>./moba-linux-x64 linux-servis</code>.</li></ol></div>
</div>
<div class="g2" style="margin-top:28px;align-items:start"><div class="prose"><h3>Then, on every system</h3><ol><li><b>Open an account:</b> on the panel's home page continue with Google or GitHub, or enter your e-mail and a password and confirm the e-mail with the link you receive.</li><li><b>Choose the folder</b> with your site (it needs an <code>index.html</code>) and click “Publish”.</li><li><b>Choose a name</b> and click “Claim”: your site is at <code>name.{DOMAIN}</code>.</li><li><b>Make a backup</b> or print the recovery key (the “This computer” tab).</li></ol><p>More detail, with forms, orders and data: the <a href="{{GUIDE}}">guide</a>.</p></div>
<div class="prose"><h3>Free until 31 Dec 2027</h3><ul><li>Moba is a preview release and free for everyone until 31 December 2027, for a site of up to 25 MB.</li><li>On one account: the first 2 sites run at once, and up to 5 sites with approval.</li><li>Nothing is charged automatically. The price for the time after that is published at least 3 months in advance.</li><li>Everything about it: <a href="{{PRICE}}">Prices and limits</a>.</li></ul></div></div></div></section>
<section class="s" id="forma"><div class="wrap"><div class="g2" style="align-items:start"><div>{hd("Contact", "Questions and reports")}<p class="lead-p">Stuck at the first run, need a second site or a longer trial, or want to report a fake or harmful site? Write to us through the form.</p></div>{form("en")}</div></div></section>'''),
}
C["terms"] = {
 "sr": ("Uslovi korišćenja", "Uslovi korišćenja servisa Moba (mobaweb.net) su u pripremi.",
  '<section class="soon"><div class="wrap"><span class="tag">U pripremi</span><h1>Uslovi korišćenja</h1><p style="color:var(--ink2);font-size:19px;max-width:560px;margin:16px auto 28px">Uslovi korišćenja su u pripremi i biće objavljeni na ovoj stranici. <a href="{PRIV}">Politika privatnosti</a> je već objavljena.</p><a class="btn" href="{ACCESS}?k=q#forma">Imaš pitanje? Piši nam</a></div></section>'),
 "en": ("Terms of use", "The terms of use of the Moba service (mobaweb.net) are being prepared.",
  '<section class="soon"><div class="wrap"><span class="tag">Coming soon</span><h1>Terms of use</h1><p style="color:var(--ink2);font-size:19px;max-width:560px;margin:16px auto 28px">The terms of use are being prepared and will be published on this page. The <a href="{PRIV}">privacy policy</a> is already published.</p><a class="btn" href="{ACCESS}?k=q#forma">Have a question? Write to us</a></div></section>'),
}


# ------------------------------------------------------------------ PRIVACY
# Who runs the service. Fill in before relying on this page: name (or company), address, contact.
OPERATOR_SR = 'Miloje Janjić, fizičko lice, mejl <a href="mailto:mobaweb.admin@gmail.com">mobaweb.admin@gmail.com</a>'
OPERATOR_EN = 'Miloje Janjić, a private individual, e-mail <a href="mailto:mobaweb.admin@gmail.com">mobaweb.admin@gmail.com</a>'
UPDATED_SR, UPDATED_EN = "27. novembar 2026.", "27 November 2026"
C["priv"] = {
 "sr": ("Politika privatnosti", "Koje podatke Moba (mobaweb.net) prikuplja, zašto, koliko ih čuva i koja su tvoja prava.",
  phero("Politika privatnosti", "Koje podatke prikupljamo, zašto, koliko ih čuvamo i koja su tvoja prava. Poslednja izmena: " + UPDATED_SR) + f'''<section class="s"><div class="wrap">{hd("Privatnost", "Koje podatke prikupljamo i zašto")}</div><div class="wrap doc"><div class="prose">
<h2>Ko je odgovoran za podatke</h2><p>{("Servisom Moba (mobaweb.net) upravlja: " + OPERATOR_SR + ".") if OPERATOR_SR else "Servisom Moba (mobaweb.net) upravlja njegov operater."} Za sva pitanja o podacima piši na taj mejl ili preko <a href="{{ACCESS}}?k=q#forma">forme za pitanja</a>.</p>
<p>Ova politika važi za sajt mobaweb.net, za program Moba i za kapiju preko koje se sajtovi korisnika prikazuju na adresama oblika ime.mobaweb.rs.</p>
<h2>Ukratko</h2><ul><li>Sajt ne koristi kolačiće za praćenje, alate za praćenje ni oglase. Kolačići postoje samo na privatnim sajtovima, posle unete lozinke, i za prijavu na nalog (vidi niže).</li><li>Ne prodajemo i ne ustupamo podatke drugima.</li><li>Brojimo posete, ali ne beležimo ko je posetilac.</li><li>Poruke sa formi na sajtovima korisnika kapija šifruje čim ih primi i čuva ih samo šifrovane; kasnije ne može da ih otvori.</li></ul>
<h2>Ako samo posećuješ sajt</h2><p>Kad otvoriš mobaweb.net ili sajt nekog korisnika, server vidi tvoju IP adresu, jer bez nje stranica ne može da ti se pošalje. Adresu ne upisujemo u evidenciju poseta. Privremeno je koristimo u radnoj memoriji servera da ograničimo broj poruka sa jedne adrese i tako zaustavimo zloupotrebu.</p>
<p><b>Privatni sajtovi.</b> Vlasnik može da zaštiti sajt lozinkom. Kapija čuva samo otisak lozinke, ne i lozinku. Posle tačne lozinke pregledač dobija kolačić „moba_pristup“ koji važi 30 dana i služi samo da se lozinka ne traži ponovo; u njemu nema podataka o posetiocu. Isti kolačić dobija i ko otvori link za ulaz koji je vlasnik poslao; tada važi najviše do isteka linka. Privatni sajtovi se ne kopiraju kod komšija. Lozinka određuje ko od posetilaca vidi sajt; to nije šifrovanje sadržaja: kapija čuva kopiju fajlova sajta da bi ga prikazivala, pa ih operater kapije tehnički može pročitati. Poruke sa formi i rezervacije su drugačije: šifrovane su tako da ih čita samo vlasnik.</p>
<p><b>Slike.</b> Ako vlasnik uključi optimizaciju slika, Moba na njegovom računaru pre objave uklanja iz fotografija EXIF podatke (među njima i GPS lokaciju i model aparata). Originalne fotografije na računaru vlasnika se ne menjaju.</p>
<p>Za svaki sajt brojimo koliko je stranica prikazano po danu, koje su stranice otvarane, koje tražene adrese ne postoje i koliko je podataka preneto. Ako je posetilac došao preko linka sa drugog sajta, pamti se samo domen tog sajta (npr. google.com), ne cela adresa. Uz brojeve se ne čuva nikakav podatak o posetiocu: ni IP adresa, ni kolačić, ni oznaka uređaja. Ove brojeve vidi samo vlasnik sajta, u svom programu. Dnevne brojeve čuvamo 90 dana, a ukupan zbir trajno.</p>
<p>Fontovi i skripte se učitavaju sa našeg servera, bez spoljnih servisa.</p>
<h2>Ako nam pišeš preko forme</h2><p>Čuvamo ono što upišeš (ime, mejl ili telefon, željeno ime sajta, poruku), vreme slanja, jezik stranice i IP adresu sa koje je poruka poslata. Podatke koristimo da ti odgovorimo i da obradimo zahtev za pristup. Osnov je tvoj zahtev, odnosno preduzimanje radnji pre zaključenja ugovora.</p><p>Poruke brišemo kad zahtev rešimo, a najkasnije posle 12 meseci.</p>
<h2>Ako koristiš Mobu</h2><p>Na svom računaru program koristiš bez naloga i lozinke. Za objavu sajta preko mobaweb.net otvaraš nalog (iz programa, mejlom ili Google nalogom). Na kapiji se o tvom nalogu čuva:</p>
<ul><li>javni ključ i oznaka sajta, koje program sam napravi,</li><li>nasumična oznaka instalacije programa, ista za sve sajtove na jednom računaru, da bi se brojali računari a ne samo sajtovi (ne govori ništa o računaru),</li><li>ime sajta koje izabereš,</li><li>stanje naloga, rok važenja, dozvoljena veličina i napomena operatera,</li><li>datum otvaranja naloga i IP adresa sa koje je otvoren, radi ograničenja broja probnih naloga,</li><li>grad, samo ako ga sam izabereš za mapu mreže; vlasnik sajta čiju kopiju čuvaš vidi samo taj grad, ne i tvoj sajt,</li><li>sadržaj sajta koji objaviš, koji je po svojoj nameni javan.</li></ul>
<p><b>Nalog na sajtu.</b> Za objavu sajta potreban je nalog na sajtu mobaweb.net, koji otvaraš u Mobi. Preko njega stanje sajta i statistiku vidiš i sa drugog uređaja. Kapija čuva i tvoj mejl i otisak lozinke (ne lozinku), kao i vreme otvaranja naloga. Mejl koristimo samo za potvrdu adrese, za link za novu lozinku kad ga zatražiš i za obaveštenja o nalogu. Posle prijave pregledač dobija kolačić „moba_nalog“ koji važi 30 dana, ili do odjave, i služi samo za prijavu. Nalog služi samo za pregled; sva podešavanja sajta ostaju u Mobi. Nalog možeš da otvoriš i da se prijavljuješ i preko Google ili GitHub naloga. Tada Google, odnosno GitHub, vidi da se prijavljuješ na mobaweb.net, a kapiji javlja samo tvoj potvrđeni mejl i oznaku tvog naloga kod njih; kapija ne dobija ni lozinku ni druge podatke, i ne može ništa da radi u tvom Google ili GitHub nalogu. Taj nalog tada nema lozinku dok je ne dodaš. Nalog brišeš sam u Mobi (kartica „Nalog na sajtu kapije“); tada se brišu i svi sajtovi na njemu. Nalog se briše i kad se sajt ukloni sa kapije.</p><p><b>Kopija za oporavak (ako je uključiš).</b> Ako u Mobi uključiš ključ za oporavak, kapija čuva šifrovanu kopiju ključa sajta, podešavanja, podataka i poruka. Kapija i operater ne mogu da je otvore: otvara je samo tvoj ključ, koji kapija nikad ne vidi. Ako je ključ u tri dela, kapija čuva i treći deo i pokazuje ga samo tebi, posle prijave na nalog; sam taj deo ne otvara ništa. Kopija i deo ključa se brišu kad isključiš oporavak ili obrišeš nalog.</p>
<p>Dok je program povezan, kapija vidi i tvoju trenutnu IP adresu, a operater je vidi u upravljanju kapijom (radi podrške i zaštite od zloupotrebe). Kapija je ne upisuje ni u evidenciju ni u dnevnik: kad se program isključi, adrese više nema. Privatni ključ, tvoji fajlovi, podaci u kolekcijama i poruke ostaju na tvom računaru.</p>
<p>Ovi podaci su potrebni da bi usluga radila. Čuvamo ih dok nalog postoji. Kad se nalog obriše, brišu se i ime, kopija sajta i poruke na čekanju. Ostaju samo oznaka ključa i datum, i jednosmerni otisak mejla iz kog se adresa ne može pročitati, da isti ključ ili isti mejl ne bi ponovo dobio probni period. Plaćeno vreme se pri brisanju ne vraća.</p>
<h2>Komšije</h2><p>Ako u programu ostaviš uključeno čuvanje kopija, tvoj računar čuva javne stranice tuđih sajtova, a drugi računari čuvaju tvoje. Komšije ne dobijaju tvoje poruke, privatne kolekcije ni podatke o tebi. Čuvanje možeš da isključiš u programu.</p>
<h2>Poruke posetilaca sa sajtova korisnika</h2><p>Kad posetilac popuni formu na sajtu nekog korisnika, poruka stiže na kapiju (preko šifrovane veze) i kapija je odmah, pri prijemu, šifruje ključem tog korisnika. Tako šifrovanu je čuva dok se korisnikov računar ne poveže, zatim je isporuči i obriše. Pročitati je može samo program korisnika: kapija sadržaj vidi samo u trenutku prijema, ne upisuje ga nigde čitljivog i kasnije ne može da ga otvori, a ni rezervne kopije kapije ne sadrže čitljive poruke.</p>
<p><b>Porudžbine sa kodom i ograničenje slanja.</b> Kad vlasnik uključi praćenje porudžbina za neku formu, posetilac posle slanja dobija kod. Sadržaj porudžbine se šifruje kao svaka poruka, a kapija čuva samo otisak koda, status koji vlasnik postavi i njegovu napomenu za kupca, da bi kupac mogao da proveri status. To se briše šest meseci posle poslednje promene. Ako vlasnik ograniči broj poruka dnevno sa jedne adrese, kapija do kraja dana broji poruke po IP adresi, samo u radnoj memoriji. Pravila za neželjene poruke primenjuje Moba na računaru vlasnika, ne kapija.</p>
<p><b>Rezervacije termina.</b> Kad posetilac rezerviše termin, ime, telefon, mejl i napomena se odmah šifruju ključem vlasnika sajta, isto kao poruka sa forme. Kapija čuva samo koji su termini zauzeti i otisak koda rezervacije (sam kod ne), da ne bi dvoje dobilo isti termin i da posetilac može da otkaže svoj termin. Podaci o zauzetim terminima se brišu dan posle termina.</p>
<p><b>Poruke na telefonu vlasnika.</b> Ako vlasnik poveže telefon (mobaweb.net/telefon), kapija mu poruku, porudžbinu ili rezervaciju pošalje i na telefon, u trenutku kad je primi. Poruka se šifruje za taj telefon i šalje preko usluge za obaveštenja njegovog pregledača (Google za Android, Apple za iPhone), koja je prenosi ali ne može da je pročita. Na kapiji se o telefonu čuvaju samo adresa za obaveštenja, javni ključevi telefona, ime telefona koje vlasnik upiše, sajtovi i otisak tokena telefona; sama poruka se na kapiji ne čuva u čitljivom obliku. Da bi stigle i poruke koje telefon propusti (bio je ugašen, bez mreže), kapija ih čuva najviše 30 dana zapečaćene ključem tog telefona, tako da ni kapija ne može da ih otvori. Kad vlasnik sa telefona promeni stanje porudžbine ili odgovori posetiocu, kapija taj nalog, potpisan ključem telefona, čuva dok ga Moba na računaru ne izvrši, a najduže 7 dana; tekst odgovora telefon šifruje ključem Mobe vlasnika, pa ga kapija ne može pročitati, a šalje ga Moba sa mejl naloga vlasnika. Poruke na telefonu ostaju samo na telefonu. Vlasnik telefon odvezuje u programu ili na telefonu, i tada se ti podaci brišu, zajedno sa zapečaćenim porukama i nalozima tog telefona.</p>
<p>Za te podatke je odgovoran vlasnik sajta kome si pisao. Mi ih samo prenosimo po njegovom nalogu. Vlasnik je dužan da svoje posetioce obavesti kako koristi njihove podatke.</p>
<h2>Ko još učestvuje</h2><ul><li>Server je zakupljen kod pružaoca hosting usluga, koji održava opremu na kojoj se podaci nalaze.</li><li>Cloudflare vodi DNS zapise domena. Preko njega ne prolaze stranice ni poruke, već samo upiti za adresu servera.</li><li>Sertifikate za HTTPS izdaje Let's Encrypt.</li><li>Ako vlasnik poveže telefon, obaveštenja prenosi usluga njegovog pregledača (Google ili Apple), šifrovana tako da ih ne može pročitati.</li><li><b>Google Search Console.</b> Za sajtove na adresi ime.mobaweb.rs kapija jednom dnevno od Google-a preuzima podatke o pretrazi: koje su pretrage dovele do sajta, koliko puta je sajt prikazan i kliknut i na kojoj poziciji, i šalje Google-u spisak stranica (sitemap). To su zbirni podaci Google-a, bez podataka o pojedinačnim posetiocima. Vlasnik u Statistici vidi samo svoj sajt; operater tehnički ima pristup podacima svih takvih sajtova. Za sajt na sopstvenom domenu vlasnik sam povezuje svoj Google nalog; kapija tada čuva samo dozvolu za Search Console tog domena (bez lozinke), koju vlasnik u Mobi odvezuje kad hoće, a Google je tada povlači.</li></ul><p>Podatke ne prodajemo i ne dajemo trećim licima, osim kad nas zakon na to obavezuje.</p>
<h2>Kako čuvamo podatke</h2><p>Sav saobraćaj ide preko HTTPS-a. Svaka verzija sajta je potpisana ključem vlasnika. Pristup upravljanju ima samo operater.</p><p><b>Rezervne kopije.</b> Podaci kapije (nalozi, imena, rokovi, poruke koje čekaju šifrovane) svake noći idu u rezervnu kopiju, šifrovanu lozinkom koju ima samo operater. Na serveru se kopije čuvaju 14 dana. Kopije se čuvaju i u šifrovanom skladištu u oblaku (Cloudflare R2): dnevne kopije podataka 30 dana, a nedeljne kopije, koje sadrže i sajtove odobrenih naloga, oko 4 nedelje. Kopije služe samo za obnovu kapije posle kvara.</p><p><b>Brisanje i kopije.</b> Kad obrišeš nalog, on se odmah briše sa kapije i iz svakodnevnog rada. U ranijim šifrovanim kopijama ostaje dok one ne isteknu, najduže 30 dana na serveru i u oblaku. Ako bi se kapija ikad obnavljala iz takve kopije, obrisan nalog se ne vraća: kapija vodi spisak obrisanih (samo oznaka sajta i jednosmerni otisak mejla, iz kog se adresa ne može pročitati) i odmah ga ponovo briše.</p><p><b>Ako server potpuno otkaže.</b> Kapija se tada obnavlja na novom serveru iz kopija. Mogu da se izgube promene iz poslednjih 24 sata (na primer nov nalog ili poruka koja je čekala), a sajtovi se vraćaju u verziji iz nedeljne kopije. Moba vlasnika posle toga sama pošalje najnoviju verziju sajta čim se poveže, a sajtovi probnih naloga se tako i vraćaju, jer nisu u kopijama.</p>
<h2>Tvoja prava</h2><p>Po Zakonu o zaštiti podataka o ličnosti imaš pravo da tražiš uvid u podatke, ispravku, brisanje, ograničenje obrade i prenos podataka, kao i da podneseš prigovor na obradu. Zahtev pošalji preko forme i odgovorićemo u roku od 30 dana.</p><p>Ako smatraš da obrada nije u skladu sa zakonom, možeš da se obratiš Povereniku za informacije od javnog značaja i zaštitu podataka o ličnosti.</p>
<h2>Izmene</h2><p>Kad izmenimo ovu politiku, objavićemo novu verziju na ovoj stranici sa datumom izmene.</p>
</div></div></section>'''),
 "en": ("Privacy policy", "What data Moba (mobaweb.net) collects, why, how long it is kept and what your rights are.",
  phero("Privacy policy", "What data we collect, why, how long we keep it and what your rights are. Last updated: " + UPDATED_EN) + f'''<section class="s"><div class="wrap">{hd("Privacy", "What data we collect and why")}</div><div class="wrap doc"><div class="prose">
<h2>Who is responsible for the data</h2><p>{("The Moba service (mobaweb.net) is run by: " + OPERATOR_EN + ".") if OPERATOR_EN else "The Moba service (mobaweb.net) is run by its operator."} For any question about data, write to us through the <a href="{{ACCESS}}?k=q#forma">contact form</a>.</p>
<p>This policy covers the mobaweb.net website, the Moba program and the gateway that shows users' sites at addresses of the form name.mobaweb.rs.</p>
<h2>In short</h2><ul><li>The site uses no tracking cookies, tracking tools or ads. Cookies exist only on private sites, after the password is entered, and for signing in to the account (see below).</li><li>We do not sell or hand over data to others.</li><li>We count visits but do not record who the visitor is.</li><li>Messages from forms on users' sites are encrypted by the gateway as soon as it receives them and kept only encrypted; it cannot open them later.</li></ul>
<h2>If you only visit a site</h2><p>When you open mobaweb.net or a user's site, the server sees your IP address, because a page cannot be sent to you without it. We do not write the address into any record of visits. We use it briefly in the server's working memory to limit the number of messages from one address and so stop abuse.</p>
<p><b>Private sites.</b> An owner can protect a site with a password. The gateway keeps only a fingerprint of the password, not the password. After the right password the browser gets the cookie “moba_pristup”, valid for 30 days, used only so the password is not asked again; it holds no information about the visitor. Whoever opens an entry link sent by the owner gets the same cookie, valid at most until the link expires. Private sites are not copied to neighbours. The password decides which visitors see the site; it is not encryption of the content: the gateway keeps a copy of the site files in order to show them, so the gateway operator can technically read them. Form messages and bookings are different: they are encrypted so that only the owner can read them.</p>
<p><b>Images.</b> If the owner turns on image optimization, Moba removes EXIF data (including GPS location and camera model) from photos on the owner's computer before publishing. The original photos on the owner's computer are not changed.</p>
<p>For each site we count how many pages were shown per day, which pages were opened, which requested addresses do not exist and how much data was transferred. If the visitor came through a link on another site, only that site's domain is kept (e.g. google.com), never the full address. Nothing about the visitor is stored with the numbers: no IP address, no cookie, no device identifier. Only the site's owner sees these numbers, in their own program. Daily numbers are kept for 90 days and the overall total permanently.</p>
<p>Fonts and scripts are loaded from our own server, with no outside services.</p>
<h2>If you write to us through the form</h2><p>We keep what you enter (name, email or phone, wanted site name, message), the time of sending, the page language and the IP address the message was sent from. We use it to reply and to handle a request for access. The basis is your request, that is, taking steps before entering into a contract.</p><p>We delete messages once the request is dealt with, and after 12 months at the latest.</p>
<h2>If you use Moba</h2><p>On your own computer you use the program without an account or a password. To publish a site through mobaweb.net you open an account (from the program, with an e-mail address or a Google account). The gateway keeps the following about your account:</p>
<ul><li>the public key and site ID, which the program creates by itself,</li><li>a random mark of the program installation, the same for all sites on one computer, so that computers and not only sites are counted (it says nothing about the computer),</li><li>the site name you choose,</li><li>the account status, expiry date, allowed size and the operator's note,</li><li>the date the account was opened and the IP address it was opened from, to limit the number of trial accounts,</li><li>the city, only if you choose one for the network map; the owner of a site you keep a copy of sees only that city, not your site,</li><li>the content of the site you publish, which is public by its purpose.</li></ul>
<p><b>Account on the site.</b> Publishing a site requires an account on the mobaweb.net site, which you open in Moba. With it you also see the state of the site and the statistics from another device. The gateway keeps your e-mail and a fingerprint of the password (not the password), and the time the account was opened. We use the e-mail only to confirm the address, for a new-password link when you ask for one and for notices about the account. After signing in the browser gets the cookie “moba_nalog”, valid for 30 days or until you sign out, used only for signing in. The account is only for viewing; every setting of the site stays in Moba. You can also open the account and sign in with a Google or GitHub account. Google or GitHub then sees that you sign in to mobaweb.net and tells the gateway only your verified e-mail and the ID of your account there; the gateway gets no password or other data and cannot do anything in your Google or GitHub account. Such an account has no password until you add one. You delete the account yourself in Moba (the “Account on the gateway site” card); every site on it is deleted too. The account is also deleted when the site is removed from the gateway.</p><p><b>Recovery copy (if you turn it on).</b> If you turn on the recovery key in Moba, the gateway keeps an encrypted copy of the site key, settings, data and messages. The gateway and the operator cannot open it: only your key opens it, and the gateway never sees that key. If the key is in three parts, the gateway also keeps part 3 and shows it only to you, after you sign in to the account; that part alone opens nothing. The copy and the key part are deleted when you turn recovery off or delete the account.</p>
<p>While the program is connected the gateway also sees your current IP address, and the operator sees it in the gateway management (for support and protection against abuse). The gateway does not write it to any record or log: when the program disconnects, the address is gone. The private key, your files, the data in your collections and your messages stay on your computer.</p>
<p>This data is needed for the service to work. We keep it while the account exists. When an account is deleted, the name, the copy of the site and any waiting messages are deleted too. Only the key's ID and a date remain, and a one-way fingerprint of the e-mail from which the address cannot be read, so that the same key or e-mail does not get another trial. Paid time is not refunded on deletion.</p>
<h2>Neighbours</h2><p>If you leave copy-keeping switched on in the program, your computer keeps the public pages of other people's sites and other computers keep yours. Neighbours do not receive your messages, private collections or any data about you. You can switch this off in the program.</p>
<h2>Visitors' messages from users' sites</h2><p>When a visitor fills in a form on a user's site, the message reaches the gateway (over an encrypted connection) and the gateway encrypts it with that user's key right away, on receipt. It keeps it encrypted like that until the user's computer connects, then delivers and deletes it. Only the user's program can read it: the gateway sees the content only at the moment of receipt, writes it nowhere readable and cannot open it later, and the gateway's backups hold no readable messages either.</p>
<p><b>Orders with a code and sending limits.</b> When the owner turns on order tracking for a form, the visitor gets a code after sending it. The order itself is encrypted like every message; the gateway keeps only a fingerprint of the code, the status the owner sets and the owner's note for the customer, so the customer can check the status. This is deleted six months after the last change. If the owner limits the number of messages a day from one address, the gateway counts messages per IP address until the end of the day, in memory only. The rules for unwanted messages are applied by Moba on the owner's computer, not by the gateway.</p>
<p><b>Bookings.</b> When a visitor books a slot, the name, phone, email and note are encrypted with the site owner's key right away, just like a form message. The gateway keeps only which slots are taken and a fingerprint of the booking code (not the code itself), so that two people never get the same slot and the visitor can cancel their booking. Data about taken slots is deleted a day after the slot.</p>
<p><b>Messages on the owner's phone.</b> If the owner pairs a phone (mobaweb.net/phone), the gateway also sends each message, order or booking to the phone the moment it receives it. The message is encrypted for that phone and sent through its browser's notification service (Google for Android, Apple for iPhone), which carries it but cannot read it. About the phone the gateway keeps only the notification address, the phone's public keys, the phone name the owner enters, the sites and a fingerprint of the phone's token; the message itself is not kept on the gateway in readable form. So that the messages the phone missed (it was off or offline) still arrive, the gateway keeps them for at most 30 days sealed with that phone's key, so that the gateway cannot open them either. When the owner changes an order's status or replies to a visitor from the phone, the gateway keeps that order, signed with the phone's key, until Moba on the computer carries it out, for at most 7 days; the phone encrypts the text of a reply with the key of the owner's Moba, so the gateway cannot read it, and Moba sends it from the owner's mail account. Messages on the phone stay only on the phone. The owner unpairs the phone in the program or on the phone, and these data are then deleted, together with that phone's sealed messages and orders.</p>
<p>The owner of the site you wrote to is responsible for that data. We only carry it on the owner's behalf. The owner must tell their visitors how their data is used.</p>
<h2>Who else is involved</h2><ul><li>The server is rented from a hosting provider, which maintains the equipment the data is stored on.</li><li>Cloudflare runs the domain's DNS records. Pages and messages do not pass through it, only look-ups of the server address.</li><li>HTTPS certificates are issued by Let's Encrypt.</li><li>If an owner pairs a phone, notifications are carried by its browser's service (Google or Apple), encrypted so that it cannot read them.</li><li><b>Google Search Console.</b> For sites at name.mobaweb.rs the gateway takes search data from Google once a day: which searches led to the site, how often it was shown and clicked and at which position, and sends Google the list of pages (sitemap). This is Google's aggregated data, with nothing about individual visitors. An owner sees only their own site in Statistics; the operator technically has access to the data of all such sites. For a site on its own domain the owner connects their own Google account; the gateway then keeps only the Search Console permission for that domain (no password), which the owner removes in Moba at any time, and Google then withdraws it.</li></ul><p>We do not sell data or give it to third parties, except where the law requires us to.</p>
<h2>How we protect data</h2><p>All traffic goes over HTTPS. Every version of a site is signed with its owner's key. Only the operator has access to administration.</p><p><b>Backups.</b> The gateway's data (accounts, names, terms, messages waiting encrypted) goes into a backup every night, encrypted with a password only the operator has. Backups are kept on the server for 14 days. They are also kept in encrypted cloud storage (Cloudflare R2): daily backups of the data for 30 days, and weekly backups, which also contain the sites of approved accounts, for about 4 weeks. Backups are used only to restore the gateway after a failure.</p><p><b>Deletion and backups.</b> When you delete your account, it is deleted from the gateway and from day-to-day operation at once. It stays in earlier encrypted backups until they expire, at most 30 days on the server and in the cloud. If the gateway were ever restored from such a backup, the deleted account does not come back: the gateway keeps a list of deletions (only the site's ID and a one-way fingerprint of the e-mail, from which the address cannot be read) and deletes it again at once.</p><p><b>If the server fails completely.</b> The gateway is then restored on a new server from the backups. Changes from the last 24 hours can be lost (for example a new account or a message that was waiting), and sites come back in the version from the weekly backup. The owner's Moba then sends the newest version of the site by itself as soon as it connects; this is also how the sites of trial accounts come back, since they are not in the backups.</p>
<h2>Your rights</h2><p>Under the Serbian Law on Personal Data Protection you have the right to ask for access to your data, correction, deletion, restriction of processing and data portability, and to object to processing. Send a request through the form and we will reply within 30 days.</p><p>If you believe the processing is not lawful, you can contact the Commissioner for Information of Public Importance and Personal Data Protection of the Republic of Serbia.</p>
<h2>Changes</h2><p>When we change this policy, we will publish the new version on this page with the date of the change.</p>
</div></div></section>'''),
}

# ------------------------------------------------------------------ PRICING (25. 11. 2026)
# Free until 31 Dec 2027 (MJ). Limits as in the gateway rules: 25 MB, 2 sites at once, up to 5 with approval.
FREE_UNTIL_SR, FREE_UNTIL_EN = "31. decembra 2027.", "31 December 2027"
C["price"] = {
 "sr": ("Cene i ograničenja", "Moba je u probnom izdanju i besplatna do 31. decembra 2027. Šta dobijaš, koja su ograničenja i šta biva posle.",
  phero("Cene i ograničenja", "Moba je u probnom izdanju i besplatna za sve do " + FREE_UNTIL_SR + " Ovde je sve što treba da znaš pre preuzimanja.") + f'''<section class="s"><div class="wrap">{hd("Besplatno", "Šta dobijaš do " + FREE_UNTIL_SR)}<div class="prose narrow">
<table class="tbl"><tbody>
<tr><th>Cena</th><td>0 dinara do {FREE_UNTIL_SR} Bez kartice i bez naplate.</td></tr>
<tr><th>Veličina sajta</th><td>do 25 MB (fotografije Moba sama smanji pri objavi). Treba ti više? Javi nam se.</td></tr>
<tr><th>Sajtova na jednom nalogu</th><td>prva 2 rade odmah, a do 5 uz odobrenje operatera</td></tr>
<tr><th>Adresa</th><td><code>ime.{DOMAIN}</code> sa HTTPS-om, ili tvoj domen (npr. <code>www.mojafirma.rs</code>)</td></tr>
<tr><th>Forme, porudžbine, rezervacije, statistika</th><td>sve uključeno</td></tr>
<tr><th>Podrška</th><td>mejlom i preko <a href="{{ACCESS}}?k=q#forma">forme za pitanja</a></td></tr>
</tbody></table>
<h3>Posle {FREE_UNTIL_SR}</h3><ul><li>Cenu za period posle toga objavljujemo na ovoj stranici najmanje 3 meseca ranije, i javljamo je mejlom.</li><li>Ništa se ne naplaćuje automatski. Ako ne nastaviš, sajt se samo više ne prikazuje preko Mobe.</li><li>Sajt je uvek tvoj: originalni folder je na tvom računaru, a rezervnu kopiju sa porukama i podacima preuzimaš kad hoćeš.</li></ul>
<h3>Probno izdanje</h3><p>Moba je nova i još se razvija. Program još nema digitalni potpis, pa Windows pri prvom pokretanju upozorava (vidi <a href="{{ACCESS}}#pokretanje">prvo pokretanje</a>). Može da se desi greška ili kraći prekid; zato čuvaj rezervnu kopiju ili ključ za oporavak.</p>
</div></div></section>
<section class="s alt"><div class="wrap">{hd("Bez tvog računara", "Šta radi kad ti je računar ugašen")}<div class="prose narrow">
<table class="tbl"><thead><tr><th></th><th>Računar uključen</th><th>Računar ugašen</th></tr></thead><tbody>
<tr><th>Sajt (stranice, slike)</th><td>radi</td><td>radi: poslednja objavljena verzija, sa kapije ili od komšija</td></tr>
<tr><th>Poruke sa formi i porudžbine</th><td>stižu odmah u Mobu</td><td>čekaju šifrovane na kapiji i stižu kad uključiš računar</td></tr>
<tr><th>Rezervacije termina</th><td>rade</td><td>rade: kapija pazi da dvoje ne dobije isti termin; podaci stižu u Mobu, a potvrda mejlom posetiocu kad uključiš računar</td></tr>
<tr><th>Nova objava</th><td>radi</td><td>ne, objavljuješ sa računara</td></tr>
<tr><th>Zakazana objava</th><td>radi</td><td>radi: sajt čeka na kapiji i objavljuje se u zadato vreme</td></tr>
<tr><th>Statistika</th><td>broji se</td><td>broji se na kapiji</td></tr>
</tbody></table>
<p>Ako ne radi kapija (server), ne radi nijedan sajt dok je ne vratimo. Kapija ima noćne kopije u oblaku i pripremljen prelazak na drugi server.</p>
</div></div></section>
<section class="s"><div class="wrap">{hd("Privatnost", "Šta je javno, a šta nije")}<div class="prose narrow"><ul>
<li><b>Javni sajt</b> vide svi. Kopije kod komšija i na kapiji su kopije tog javnog sajta.</li>
<li><b>Privatni sajt</b> (sa lozinkom) posetioci ne vide bez lozinke, ali fajlovi nisu šifrovani od operatera kapije. Za tajne podatke ne koristi sajt.</li>
<li><b>Poruke sa formi</b> kapija šifruje ključem tvoje Mobe čim ih primi; čuva ih i prenosi samo šifrovane.</li>
<li><b>Kopija za oporavak</b> (ključ za oporavak) je šifrovana tvojim ključem i opciona. Odvojeno od nje, kapija jednom nedeljno čuva šifrovanu kopiju sajtova odobrenih naloga u oblaku.</li>
</ul><p>Detaljno: <a href="{{PRIV}}">politika privatnosti</a>. Uslugom upravlja Miloje Janjić (fizičko lice), <a href="mailto:mobaweb.admin@gmail.com">mobaweb.admin@gmail.com</a>.</p></div></div></section>
{band("Budi online već danas!", "Besplatno do " + FREE_UNTIL_SR, "Preuzmi Mobu")}'''),
 "en": ("Prices and limits", "Moba is a preview release and free until 31 December 2027. What you get, the limits and what happens after.",
  phero("Prices and limits", "Moba is a preview release and free for everyone until " + FREE_UNTIL_EN + ". Everything you need to know before downloading.") + f'''<section class="s"><div class="wrap">{hd("Free", "What you get until " + FREE_UNTIL_EN)}<div class="prose narrow">
<table class="tbl"><tbody>
<tr><th>Price</th><td>nothing until {FREE_UNTIL_EN}. No card and no charge.</td></tr>
<tr><th>Site size</th><td>up to 25 MB (Moba shrinks photos when publishing). Need more? Get in touch.</td></tr>
<tr><th>Sites on one account</th><td>the first 2 run at once, up to 5 with the operator's approval</td></tr>
<tr><th>Address</th><td><code>name.{DOMAIN}</code> with HTTPS, or your own domain (e.g. <code>www.mycompany.com</code>)</td></tr>
<tr><th>Forms, orders, bookings, statistics</th><td>all included</td></tr>
<tr><th>Support</th><td>by e-mail and through the <a href="{{ACCESS}}?k=q#forma">question form</a></td></tr>
</tbody></table>
<h3>After {FREE_UNTIL_EN}</h3><ul><li>The price for the time after that is published on this page at least 3 months in advance, and announced by e-mail.</li><li>Nothing is charged automatically. If you do not continue, the site is simply no longer shown through Moba.</li><li>The site is always yours: the original folder is on your computer, and you can download a backup with messages and data at any time.</li></ul>
<h3>Preview release</h3><p>Moba is new and still being developed. The program has no digital signature yet, so Windows warns at the first run (see <a href="{{ACCESS}}#pokretanje">the first run</a>). An error or a short outage can happen; keep a backup or the recovery key.</p>
</div></div></section>
<section class="s alt"><div class="wrap">{hd("Without your computer", "What works when your computer is off")}<div class="prose narrow">
<table class="tbl"><thead><tr><th></th><th>Computer on</th><th>Computer off</th></tr></thead><tbody>
<tr><th>The site (pages, images)</th><td>works</td><td>works: the last published version, from the gateway or neighbours</td></tr>
<tr><th>Form messages and orders</th><td>arrive in Moba at once</td><td>wait encrypted at the gateway and arrive when you turn the computer on</td></tr>
<tr><th>Bookings</th><td>work</td><td>work: the gateway makes sure two people never get the same slot; the details reach Moba, and the visitor's e-mail confirmation goes out when you turn the computer on</td></tr>
<tr><th>Publishing</th><td>works</td><td>no, you publish from the computer</td></tr>
<tr><th>Scheduled publishing</th><td>works</td><td>works: the site waits on the gateway and is published at the set time</td></tr>
<tr><th>Statistics</th><td>counted</td><td>counted at the gateway</td></tr>
</tbody></table>
<p>If the gateway (the server) is down, no site works until we bring it back. The gateway has nightly copies in the cloud and a prepared move to another server.</p>
</div></div></section>
<section class="s"><div class="wrap">{hd("Privacy", "What is public and what is not")}<div class="prose narrow"><ul>
<li><b>A public site</b> is seen by everyone. The copies at neighbours and at the gateway are copies of that public site.</li>
<li><b>A private site</b> (with a password) is not seen by visitors without the password, but its files are not encrypted from the gateway's operator. Do not use a site for secret data.</li>
<li><b>Form messages</b> are encrypted with your Moba's key as soon as the gateway receives them; it keeps and carries them only encrypted.</li>
<li><b>The recovery copy</b> (recovery key) is encrypted with your key and optional. Apart from it, once a week the gateway keeps an encrypted copy of approved accounts' sites in the cloud.</li>
</ul><p>In detail: <a href="{{PRIV}}">privacy policy</a>. The service is run by Miloje Janjić (a private individual), <a href="mailto:mobaweb.admin@gmail.com">mobaweb.admin@gmail.com</a>.</p></div></div></section>
{band("Get online today!", "Free until " + FREE_UNTIL_EN + ".", "Download Moba")}'''),
}

# ------------------------------------------------------------------ Vesti / News (0.22.0)
# Važnije novosti, najnovije prvo: (datum, verzija, naslov sr, tekst sr, naslov en, tekst en).
# Uz svaku važniju izmenu ovde dodaj red na vrh.
NEWS = [
    ("2026-12-05", "0.39.0", "Graditelj čuva objavljeni sajt",
     "Kad je sajt već objavljen, graditelj ne menja njegov šablon, nego jednim klikom pravi nov sajt u Mobi, sa svojom adresom, podacima i formama. Podaci i forme dva sajta se više ne mešaju, a brisanje sajta iz graditelja briše samo ono što je on napravio.",
     "The builder keeps a published site safe",
     "When a site is already published, the builder does not change its template; with one click it makes a new site in Moba, with its own address, data and forms. The data and forms of two sites no longer mix, and deleting a site from the builder deletes only what the builder made."),
    ("2026-12-04", "0.37.0", "Graditelj: blog",
     "U graditelju sada možeš da vodiš blog: tekstove pišeš u Podacima, najnoviji su na početnoj, a svaki dobija svoju stranicu, na latinici, ćirilici i engleskom. Blog može da se doda svakom sajtu, a postoji i šablon za lični sajt.",
     "Builder: blog",
     "You can now keep a blog in the builder: you write the posts in the Data, the newest are on the home page and each gets a page of its own, in Latin, Cyrillic and English. A blog can be added to any site, and there is a template for a personal site."),
    ("2026-12-04", "0.36.1", "Graditelj: Atelje",
     "Slikari i fotografi sada mogu da naprave sajt ateljea: radovi sa fotografijama, kategorijama i dugmadima za filter, cene i upit za saradnju.",
     "Builder: Studio",
     "Painters and photographers can now make a studio site: works with photos, categories and filter buttons, prices and an enquiry form."),
    ("2026-12-03", "0.35.0", "Graditelj: 20 stilova",
     "Graditelj sada ima 20 stilova, od mirnih i čitkih do odvažnih i tamnih. Stil i paletu biraš iz liste u kojoj odmah vidiš boje i slova.",
     "Builder: 20 styles",
     "The builder now has 20 styles, from calm and readable to bold and dark. You choose the style and the palette from a list where you see the colours and the typefaces right away."),
    ("2026-12-03", "0.34.0", "Graditelj: slova, palete i brisanje sajta",
     "U graditelju biraš slova i jednu od 16 paleta boja, raspoređenih po pravilu 60-30-10. Sajt koji ti se ne dopada obrišeš jednim dugmetom, zajedno sa formama i podacima koje je napravio. Gotov sajt izvezeš u folder i objaviš kao i svaki drugi, a cene i radno vreme se i dalje sami osvežavaju.",
     "Builder: typefaces, palettes and deleting a site",
     "In the builder you choose the typefaces and one of 16 colour palettes, laid out by the 60-30-10 rule. A site you don't like is deleted with one button, together with the forms and data it made. You export the finished site to a folder and publish it like any other, and the prices and opening hours still update themselves."),
    ("2026-12-03", "0.33.0", "Graditelj: tim, recenzije, pitanja i engleski",
     "Sajtu iz graditelja možeš da dodaš svoj tim, recenzije svojih gostiju i česta pitanja. Sajt može da ima i englesku verziju: pored svakog teksta upišeš engleski, a sve ostalo na stranici je prevedeno. Ćirilicu možeš da ispraviš reč po reč, a gotov sajt da izvezeš u folder.",
     "Builder: team, reviews, questions and English",
     "You can add your team, your guests' reviews and frequently asked questions to a site from the builder. The site can also have an English version: you type the English next to each text, and everything else on the page is translated. You can correct the Cyrillic word by word and export the finished site to a folder."),
    ("2026-12-03", "0.32.0", "Graditelj sajta: radno vreme, boje i fotografije",
     "Radno vreme biraš po danima, sa pauzom ili non-stop. Sajt dobija dve boje, sa gotovim paletama ili predlogom druge boje uz tvoju. Za fotografiju biraš oblik i deo koji mora da se vidi. Pregled sam ode na deo koji uređuješ, a nadogradnja Mobe je jedan klik.",
     "Site builder: opening hours, colours and photos",
     "You choose the opening hours by day, with a break or round the clock. The site gets two colours, from ready palettes or a suggested second colour to go with yours. For a photo you choose its shape and the part that must stay in view. The preview jumps to the part you are editing, and updating Moba is one click."),
    ("2026-12-03", "0.31.0", "Napravi sajt bez pisanja koda",
     "Nemaš sajt? U Mobi izaberi čime se baviš (frizer, restoran, radnja, majstor, škola, smeštaj, prostor za proslave, iznajmljivanje opreme) i dobiješ celu stranicu sa primerom teksta, cenama i formom. Menjaš tekst, fotografije, boje i redosled delova i odmah vidiš kako izgleda. Sajt ima i ćirilicu, radno vreme sa „otvoreno sada“ i mapu. Cene menjaš u Podacima, a sajt se sam osveži.",
     "Build a site without writing code",
     "No site yet? In Moba choose what you do (hairdresser, restaurant, shop, tradesman, school, accommodation, party venue, equipment rental) and get a whole page with example text, prices and a form. Change the text, photos, colours and the order of the parts and see the result at once. The site also has a Cyrillic version, opening hours with “open now” and a map. You change prices in the Data and the site updates itself."),
    ("2026-12-03", "0.30.0", "Poruke šifrovane već kod posetioca, lakše podešavanje mejla, razlike između objava",
     "Poruka sa forme sada može da se šifruje već u pregledaču posetioca, pa je ni kapija ne vidi; forma napravljena u Mobi to radi sama. Mejl za obaveštenja podešavaš upisom svoje adrese: Moba prepozna provajdera, popuni server i kaže koja lozinka treba. U istoriji objava vidiš šta se tačno promenilo između bilo koje dve objave, red po red.",
     "Messages encrypted at the visitor, easier e-mail setup, differences between publishes",
     "A form message can now be encrypted already in the visitor's browser, so not even the gateway sees it; a form made in Moba does this by itself. You set up the e-mail for notices by typing your address: Moba recognises the provider, fills in the server and tells you which password it needs. In the publishing history you see exactly what changed between any two publishes, line by line."),
    ("2026-12-03", "0.29.3", "Kod Mobe je javan",
     "Ceo kod Mobe i kapije je sada javan na GitHub-u. Svako može da pročita šta Moba radi i da iz istog koda dobije isti program koji preuzimaš ovde. Kod smeš da koristiš i menjaš za sebe, svoju firmu ili školu (licenca FSL-1.1-ALv2). Link je u podnožju sajta i u Mobi, u delu Ovaj računar.",
     "Moba's code is public",
     "All of the code of Moba and the gateway is now public on GitHub. Anyone can read what Moba does and get the same program you download here from the same code. You may use and change the code for yourself, your company or your school (license FSL-1.1-ALv2). The link is at the bottom of the site and in Moba, under This computer."),
    ("2026-12-02", "0.29.0", "Moba na Macu i Linuxu kao prava aplikacija",
     "Na Macu se Moba sada prevuče u Aplikacije i otvara dvoklikom, bez Terminala. Na Macu i Linuxu u delu Ovaj računar možeš da uključiš da se Moba pokreće sa računarom, i tu je zatvaraš. Stranica sa rokom (akcija, prijava) sada i Google-u unapred kaže kada ističe, pa je on ne prikazuje posle toga.",
     "Moba on Mac and Linux as a real app",
     "On a Mac you now drag Moba to Applications and open it with a double-click, without Terminal. On Mac and Linux you can turn on in This computer that Moba starts with the computer, and close it there. A page with an end date (a sale, a sign-up) now also tells Google in advance when it ends, so Google stops showing it after that."),
    ("2026-12-02", "0.28.0", "Brže upozorenje kad serveru nešto fali",
     "Server Mobe sada na pet minuta javlja ako mu ponestaje mesta na disku, ako sertifikat za HTTPS ne bude obnovljen na vreme ili ako noćna rezervna kopija ne uspe. Tako operater reaguje pre nego što bilo šta primetiš. Za tebe se ništa ne menja.",
     "Faster warning when the server is short of something",
     "The Moba server now reports within five minutes if it runs short of disk space, if the HTTPS certificate is not renewed in time, or if the nightly backup fails. So the operator acts before you notice anything. Nothing changes for you."),
    ("2026-12-02", "0.27.0", "Google pretraga u Statistici",
     "U Statistici sada vidiš šta su ljudi tražili na Google-u pre nego što su došli na tvoj sajt, koliko puta je sajt prikazan i kliknut i na kojoj je poziciji. Za sajtove na adresi mobaweb.rs to stiže samo; za sajt na svom domenu povežeš svoj Google nalog jednim klikom u kartici Sopstveni domen. Google podatke daje sa 2–3 dana zakašnjenja.",
     "Google search in Statistics",
     "In Statistics you now see what people searched for on Google before they came to your site, how often the site was shown and clicked, and at which position. For sites at mobaweb.rs it comes by itself; for a site on your own domain you connect your Google account with one click in the Own domain card. Google gives the data 2–3 days late."),
    ("2026-12-01", "0.26.0", "Moba se nadograđuje sama",
     "Nova verzija Mobe sada stiže sama: noću, ili kad upališ računar ako je bio ugašen. Moba je prihvata samo ako ju je potpisao izdavač, a prethodnu verziju čuva i vraća ako nova ne radi. Na Pregledu je nova kartica Novosti za Mobu, sa tvojom verzijom i onim što donose nove. Automatsku nadogradnju možeš da isključiš u delu Ovaj računar.",
     "Moba updates itself",
     "A new version of Moba now arrives by itself: at night, or when you turn the computer on if it was off. Moba accepts it only if the publisher signed it, and keeps the previous version, bringing it back if the new one does not work. The Overview has a new News for Moba card, with your version and what new ones bring. You can turn automatic updates off in This computer."),
    ("2026-12-01", "0.25.0", "Preusmerenja: stara adresa vodi na novu stranicu",
     "Kad preimenuješ ili obrišeš stranicu, staru adresu sada preusmeriš na stranicu koja ju je zamenila, jednim klikom u Statistici, kod adrese koja ne postoji. Posetioci i Google stižu na pravu stranicu, a pozicija u pretrazi se ne gubi. Preusmerenje radi i kad je računar ugašen, jer ide uz objavu, potpisano ključem sajta.",
     "Redirects: an old address leads to the new page",
     "When you rename or delete a page, you now redirect the old address to the page that replaced it, with one click in Statistics, next to the address that does not exist. Visitors and Google reach the right page, and the position in search is kept. The redirect works when the computer is off too, because it goes with the publish, signed with the site key."),
    ("2026-12-01", "0.24.0", "Nov izgled aplikacije za telefon",
     "Moba na telefonu sada izgleda kao Moba na računaru. Dole su kartice Sve, Porudžbine, Rezervacije i Poruke sa brojem novih, u zaglavlju vidiš svoj Moba nalog, a iz poruke jednim dodirom zoveš, šalješ SMS, Viber ili mejl. Dugme ✕ zatvara aplikaciju, a obaveštenja i dalje stižu. Aplikacija se sama osvežava kad je otvoriš.",
     "A new look for the phone app",
     "Moba on the phone now looks like Moba on the computer. At the bottom are All, Orders, Bookings and Messages with the number of new ones, the header shows your Moba account, and from a message you call, text, Viber or e-mail with one tap. The ✕ button closes the app, and notifications keep coming. The app updates itself when you open it."),
    ("2026-12-01", "0.23.0", "Nijedna poruka se ne gubi, ni kad je disk pun",
     "Moba i kapija sada svaku izmenu prvo trajno upišu na disk, pa tek onda prihvate. Poruku koju Moba ne uspe da sačuva (pun disk) kapija čuva i šalje ponovo. Oštećen fajl se više nikad ne prepisuje: Moba ga sačuva sa strane i u panelu ponudi vraćanje iz rezervne kopije. Odgovor koji šalješ sa telefona sada je šifrovan za tvoju Mobu, pa ga kapija ne može pročitati.",
     "No message gets lost, even when the disk is full",
     "Moba and the gateway now write every change to disk first and only then accept it. A message Moba cannot save (full disk) is kept by the gateway and sent again. A damaged file is never overwritten any more: Moba keeps it aside and offers to restore a backup in the panel. A reply you send from the phone is now encrypted for your Moba, so the gateway cannot read it."),
    ("2026-11-30", "0.22.0", "Slike i cene u podacima, Moba na telefonu i u drugim pregledačima",
     "U Podacima (baza) sliku za stavku biraš iz foldera sajta ili dodaješ novu sa računara, umesto da kucaš putanju. „HTML za sajt“ sam prikazuje cenu u izabranoj valuti (dinar, evro, dolar, marka) i datum na srpskom. Aplikacija za telefon se dodaje i iz Firefox-a, Samsung Interneta i Edge-a, a na engleskom je na mobaweb.net/phone. Uz ovo: stranica sa vestima koju upravo čitaš.",
     "Pictures and prices in the data, Moba on the phone in other browsers too",
     "In Data (database) you pick an item's picture from the site folder or add a new one from the computer, instead of typing its path. “HTML for the site” shows a price in the chosen currency (dinar, euro, dollar, mark) and dates in your language. The phone app can be added from Firefox, Samsung Internet and Edge too, and in English it is at mobaweb.net/phone. Also: this news page."),
    ("2026-11-30", "0.21.0", "Telefon: odgovori i promeni stanje porudžbine, i kad je računar ugašen",
     "Sa telefona odgovaraš posetiocu i menjaš stanje porudžbine. Telefon potpisuje svaki nalog svojim ključem; kupac novo stanje vidi odmah, a odgovor šalje Moba sa tvog mejl naloga čim se računar uključi. Poruke koje telefon propusti stižu kad ga otvoriš, a nov telefon dobije i poslednjih 50 poruka. Jezik aplikacije biraš u njenim podešavanjima.",
     "Phone: reply and change an order's status, even when the computer is off",
     "From the phone you reply to a visitor and change an order's status. The phone signs each order with its own key; the customer sees the new status at once, and Moba sends the reply from your mail account as soon as the computer is on. Messages the phone missed arrive when you open it, and a new phone also gets the last 50 messages. Choose the app's language in its settings."),
    ("2026-11-30", "0.20.1", "Novi demo: cvećara Latica",
     "Demo na mobaweb.net je sada cvećara: porudžbina buketa sa kodom za praćenje, upit, prijava na radionicu, zakazivanje dogovora za venčanje, utisci uz odobrenje i ponuda koju vlasnica menja u Mobi. Sve to vidiš i sa druge strane, u demo Mobi.",
     "A new demo: the Latica flower shop",
     "The demo on mobaweb.net is now a flower shop: a bouquet order with a tracking code, an inquiry, a workshop sign-up, booking a wedding consultation, reviews after approval and an offer the owner changes in Moba. You see it all from the other side too, in the demo Moba."),
    ("2026-11-29", "0.19.0", "Novi izgled panela",
     "Panel ima listu sa leve strane, kao upravljanje velikih servisa: Sajt, Posao i Moba, sa stranom Pregled koja na jednom ekranu pokazuje stanje sajta, posete, poslednje poruke i preporuke. Uz to, sajt se brže prikazuje i kad računar vlasnika izgubi internet.",
     "A new look for the panel",
     "The panel has a list on the left, like the dashboards of big services: Site, Business and Moba, with an Overview page that shows the site's state, visits, the latest messages and advice on one screen. Also, a site shows faster when its owner's computer loses the internet."),
    ("2026-11-27", "0.18.0", "Moba na telefonu",
     "Poruke, porudžbine i rezervacije stižu na telefon čim ih sajt primi, i kad je računar ugašen. Na telefonu otvori mobaweb.net/telefon, dodaj ga na početni ekran i poveži kodom iz panela. Poruke se šalju šifrovano, pa ih ni Google ni Apple ne mogu pročitati.",
     "Moba on the phone",
     "Messages, orders and bookings reach the phone the moment the site gets them, even when the computer is off. On the phone open mobaweb.net/phone, add it to the home screen and pair it with the code from the panel. Messages are sent encrypted, so neither Google nor Apple can read them."),
    ("2026-11-26", "0.17.0", "SEO i brzina stranica",
     "Moba proverava i brzinu: skripte koje usporavaju prikaz, prevelike stranice, slike bez dimenzija i fontove sa drugih sajtova. Za naslov i opis predlaže gotov tekst, slike niže na stranici se učitavaju tek kad zatrebaju, a Statistika pokazuje koliko je poseta stiglo iz pretraživača.",
     "SEO and page speed",
     "Moba checks speed too: scripts that slow down the page, pages that are too heavy, pictures without dimensions and fonts from other sites. It suggests ready text for titles and descriptions, pictures lower on the page load only when needed, and Statistics shows how many visits came from search engines."),
    ("2026-11-26", "0.16.0", "SEO provera i firma na mapi",
     "Ocena svake stranice za Google, sa objašnjenjem šta popraviti. Podatke o firmi (adresa, radno vreme, lokacija na mapi) upišeš jednom, a Moba ih pri objavi doda u stranice tako da ih Google prikaže uz rezultat.",
     "An SEO check and the business on the map",
     "A Google score for every page, with what to fix. You enter the business details once (address, opening hours, location on the map) and Moba adds them to the pages when publishing, so Google can show them with the result."),
    ("2026-11-26", "0.15.0", "Rokovi porudžbina i odgovor iz panela",
     "Porudžbine se ređaju po roku isporuke i označe kad kasne. Na poruku odgovaraš pravo iz panela, sa svog mejl naloga, a odgovor ostaje uz poruku.",
     "Order deadlines and replies from the panel",
     "Orders are sorted by their due time and marked when late. You reply to a message right from the panel, from your mail account, and the reply stays with the message."),
    ("2026-11-19", "0.13.0", "Ključ za oporavak",
     "Ključ od devet grupa slova i brojeva, odštampan ili u tri dela, vraća sajt, poruke i podatke na novom računaru, i kad računar otkaže a rezervne kopije nema.",
     "The recovery key",
     "A key of nine groups of letters and digits, printed or in three parts, brings the site, messages and data back on a new computer, even when the computer fails and there is no backup."),
    ("2026-11-18", "0.12.0", "Nalog na mobaweb.net",
     "Nalog otvaraš iz Mobe, a stanje sajta, rok, poruke na čekanju i posete vidiš sa bilo kog uređaja na mobaweb.net.",
     "An account on mobaweb.net",
     "You open the account from Moba, and see the site's state, its term, waiting messages and visits from any device on mobaweb.net."),
]
MON_SR = ["januar", "februar", "mart", "april", "maj", "jun", "jul", "avgust", "septembar", "oktobar", "novembar", "decembar"]
MON_EN = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"]
def news_body(sr):
    out = []
    for d, v, ts, ps, te, pe in NEWS:
        y, m, dd = (int(x) for x in d.split("-"))
        when = f"{dd}. {MON_SR[m-1]} {y}." if sr else f"{dd} {MON_EN[m-1]} {y}"
        out.append(f'<article class="news-it" id="v{v.replace(".", "-")}"><div class="news-meta"><time datetime="{d}">{when}</time><span class="news-v">{"verzija" if sr else "version"} {v}</span></div><h2>{ts if sr else te}</h2><p>{ps if sr else pe}</p></article>')
    return "".join(out)
C["news"] = {
 "sr": ("Vesti · Moba", "Šta je novo u Mobi: važnije novosti i verzija u kojoj su stigle.",
        phero("Vesti", "Važnije novosti u Mobi i verzija u kojoj su stigle.") + f'<section class="s"><div class="wrap news">{news_body(True)}</div></section>'),
 "en": ("News · Moba", "What is new in Moba: the more important news and the version that brought it.",
        phero("News", "The more important news in Moba and the version that brought it.") + f'<section class="s"><div class="wrap news">{news_body(False)}</div></section>'),
}

C["nf"] = {"sr": ("Stranica ne postoji", "Stranica koju tražiš ne postoji.",
  '<section class="soon"><div class="wrap"><span class="tag">404</span><h1>Ova stranica ne postoji</h1><p style="color:var(--ink2);font-size:19px;margin:16px auto 28px">Adresa je pogrešna ili je stranica premeštena. <span lang="en">This page does not exist.</span></p><div class="cta" style="justify-content:center"><a class="btn" href="/">Na početnu</a><a class="btn line" href="/pristup.html">Objavi svoj sajt već danas!</a></div></div></section>')}
os.makedirs(os.path.join(HERE, "en"), exist_ok=True)
for key in PAGES:
    for lang in ("sr", "en"):
        if (key == "nf" and lang == "en") or key == "acct": continue
        title, desc, body = C[key][lang]
        out = os.path.join(HERE, "" if lang == "sr" else "en", PAGES[key][0 if lang == "sr" else 1])
        open(out, "w", encoding="utf-8").write(page(lang, key, title, desc, body))
# the old download page now leads to "Pristup"
# the account (mobaweb.net/nalog/): the gateway shows it inside this page, in place of <!--NALOG-->
os.makedirs(os.path.join(HERE, "nalog"), exist_ok=True)
open(os.path.join(HERE, "nalog", "index.html"), "w", encoding="utf-8").write(page("sr", "acct", "Moj nalog · Moba", "Nalog na Mobi: stanje sajta, rok i statistika.", "<!--NALOG-->"))
os.makedirs(os.path.join(HERE, "preuzmi"), exist_ok=True)
open(os.path.join(HERE, "preuzmi", "index.html"), "w").write('<!doctype html><meta charset="utf-8"><meta http-equiv="refresh" content="0;url=../pristup.html"><link rel="canonical" href="../pristup.html"><title>Pristup</title><a href="../pristup.html">Pristup</a>')

# ------------------------------------------------------------------ robots.txt + sitemap.xml (26. 11. 2026)
# bez njih pretraživači teže nalaze sajt; nalog, kapija i 404 se ne indeksiraju
SKIP_IDX = ("nf", "acct")
urls = []
for key in PAGES:
    if key in SKIP_IDX:
        continue
    for i, lang in enumerate(("sr", "en")):
        urls.append(f"https://{MAIN}/" + ("" if lang == "sr" else "en/") + PAGES[key][i].replace("index.html", ""))
with open(os.path.join(HERE, "sitemap.xml"), "w") as f:
    f.write('<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n')
    for u in urls:
        f.write(f"  <url><loc>{html.escape(u)}</loc></url>\n")
    f.write("</urlset>\n")
with open(os.path.join(HERE, "robots.txt"), "w") as f:
    f.write(f"User-agent: *\nDisallow: /_moba/\nDisallow: /nalog\nDisallow: /s/\n\nSitemap: https://{MAIN}/sitemap.xml\n")
# 0.26.0: novosti za panel Mobe (kartica „Novosti za Mobu“ na Pregledu), bez datuma
import json as _json
with open(os.path.join(HERE, "novosti.json"), "w", encoding="utf-8") as f:
    f.write(_json.dumps([{"v": v, "sr": ts, "srt": ps, "en": te, "ent": pe} for d, v, ts, ps, te, pe in NEWS], ensure_ascii=False))
print("ok")
