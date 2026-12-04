package main

import (
	"fmt"
	"strconv"
	"strings"
)

// The builder's look: one layout, four styles (typefaces, colours, corners)
// and the owner's colour. Phone first; no files from other sites.

// accentInk: black or white text on the accent, whichever reads better
func accentInk(hex string) string {
	if len(hex) != 7 {
		return "#ffffff"
	}
	v, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return "#ffffff"
	}
	r, g, b := float64(v>>16&255), float64(v>>8&255), float64(v&255)
	// relative luminance (sRGB, roughly)
	lum := (0.2126*r + 0.7152*g + 0.0722*b) / 255
	if lum > 0.6 {
		return "#111111"
	}
	return "#ffffff"
}

func gCSS(s GSite, st gStyle) string {
	acc := s.accent(st)
	var b strings.Builder
	for _, fam := range uniq([]string{st.Head, st.Body}) {
		slug := strings.ToLower(strings.ReplaceAll(fam, " ", "-"))
		for _, sub := range []struct{ name, rng string }{
			{"latin", "U+0000-00FF,U+0131,U+0152-0153,U+02BB-02BC,U+02C6,U+02DA,U+02DC,U+0304,U+0308,U+0329,U+2000-206F,U+20AC,U+2122,U+2191,U+2193,U+2212,U+2215,U+FEFF,U+FFFD"},
			{"latin-ext", "U+0100-02BA,U+02BD-02C5,U+02C7-02CC,U+02CE-02D7,U+02DD-02FF,U+0304,U+0308,U+0329,U+1D00-1DBF,U+1E00-1E9F,U+1EF2-1EFF,U+2020,U+20A0-20AB,U+20AD-20C0,U+2113,U+2C60-2C7F,U+A720-A7FF"},
			{"cyrillic", "U+0301,U+0400-045F,U+0490-0491,U+04B0-04B1,U+2116"},
		} {
			fmt.Fprintf(&b, "@font-face{font-family:'%s';font-style:normal;font-display:swap;font-weight:200 900;src:url(slova/%s-%s-wght-normal.woff2) format('woff2');unicode-range:%s}\n", fam, slug, sub.name, sub.rng)
		}
	}
	fall := func(f string) string {
		if gSerif[f] {
			return "'" + f + "',Georgia,serif"
		}
		return "'" + f + "',system-ui,-apple-system,'Segoe UI',sans-serif"
	}
	// 0.34.0, about 60-30-10: the paper and the ink are most of the page, the second
	// colour tints the bands, the footer and the details, the first is on the buttons
	base := st.Soft
	if base == "" {
		base = st.Paper
	}
	fmt.Fprintf(&b, ":root{--acc2:%s;--acc2-t:color-mix(in srgb,var(--acc2) 78%%,var(--ink))}\n", s.accent2(st))
	fmt.Fprintf(&b, ":root{--acc:%s;--acc-ink:%s;--paper:%s;--ink:%s;--muted:%s;--line:%s;--soft:color-mix(in srgb,var(--acc2) 9%%,%s);--r:%dpx;--hw:%d;--ht:%s;--fh:%s;--fb:%s}\n",
		acc, accentInk(acc), st.Paper, st.Ink, st.Muted, st.Line, base, st.Radius, st.HeadWeight, st.Tracking, fall(st.Head), fall(st.Body))
	if st.Dark {
		b.WriteString(":root{color-scheme:dark}\n")
	}
	b.WriteString(gCSSBase)
	b.WriteString(gStyleCSS[st.ID])
	return b.String()
}

// gStyleCSS: 0.35.0: what makes each of the newer styles its own (only that style's rules go into sajt.css)
var gStyleCSS = map[string]string{
	"cisto": `.st-cisto .sec{padding:clamp(72px,11vw,140px) 0}
.st-cisto .btn{border-radius:999px}
.st-cisto h1{font-size:clamp(2.6rem,7vw,5rem);line-height:1.04}
`,
	"mirno": `.st-mirno .sec:nth-of-type(even){background:var(--paper)}
.st-mirno .sec+.sec{border-top:1px solid var(--line)}
.st-mirno h2{font-size:clamp(1.6rem,3vw,2.2rem)}
`,
	"casopis": `.st-casopis h1{font-style:italic}
.st-casopis .sec:nth-of-type(even){background:var(--paper)}
.st-casopis .sec{border-top:1px solid var(--ink)}
.st-casopis h2{font-size:clamp(2rem,4.4vw,3.2rem)}
.st-casopis .btn{text-transform:uppercase;letter-spacing:.08em;font-size:.85rem}
`,
	"citko": `body.st-citko{font-size:19px;line-height:1.72}
.st-citko .wrap{width:min(980px,100% - 40px)}
.st-citko .sec:nth-of-type(even){background:var(--paper)}
.st-citko .sec+.sec{border-top:1px solid var(--line)}
`,
	"tipografija": `.st-tipografija h1{font-size:clamp(3rem,9.5vw,7.2rem);line-height:.94}
.st-tipografija h2{font-size:clamp(2.2rem,5.4vw,3.8rem);line-height:1}
.st-tipografija .sec:nth-of-type(even){background:var(--paper)}
.st-tipografija .sec{border-top:1px solid var(--ink)}
`,
	"sirovo": `.st-sirovo .btn,.st-sirovo .card,.st-sirovo .hero-img{border:2px solid var(--ink);box-shadow:5px 5px 0 var(--ink)}
.st-sirovo .btn:hover{transform:translate(2px,2px);box-shadow:3px 3px 0 var(--ink)}
.st-sirovo .sec{border-top:2px solid var(--ink)}
.st-sirovo h2{text-transform:uppercase}
`,
	"sport": `.st-sport h1,.st-sport h2{text-transform:uppercase}
.st-sport h1{font-size:clamp(2.2rem,6.4vw,4.8rem);line-height:1}
.st-sport .btn{text-transform:uppercase;letter-spacing:.04em}
.st-sport .sec:nth-of-type(even){background:var(--ink);color:var(--paper)}
.st-sport .sec:nth-of-type(even) .card{color:var(--ink)}
.st-sport .sec:nth-of-type(even) small,.st-sport .sec:nth-of-type(even) .head p{color:color-mix(in srgb,var(--paper) 72%,transparent)}
`,
	"svez": `.st-svez .hero{position:relative;overflow:hidden}
.st-svez .hero::before{content:"";position:absolute;width:min(46vw,420px);aspect-ratio:1;right:-8%;bottom:-20%;border-radius:28%;transform:rotate(18deg);background:color-mix(in srgb,var(--acc2) 22%,transparent);z-index:-1}
.st-svez .card{box-shadow:0 10px 30px color-mix(in srgb,var(--ink) 8%,transparent);border-color:transparent}
`,
	"pastel": `.st-pastel .btn{border-radius:999px}
.st-pastel .card{box-shadow:0 8px 24px color-mix(in srgb,var(--acc) 10%,transparent);border-color:transparent}
.st-pastel .sec:nth-of-type(even){background:color-mix(in srgb,var(--acc2) 10%,var(--paper))}
`,
	"toplo": `.st-toplo .hero{background:var(--soft)}
.st-toplo .btn{border-radius:999px;box-shadow:0 3px 0 var(--ink)}
.st-toplo .card{border:2px solid var(--line)}
`,
	"priroda": `.st-priroda .hero-img{border-radius:var(--r) var(--r) 120px var(--r)}
.st-priroda h2::after{content:"";display:block;width:36px;height:3px;border-radius:3px;background:var(--acc2);margin-top:.45em}
`,
	"butik": `.st-butik .btn{border-radius:999px}
.st-butik h1,.st-butik h2{font-style:italic}
.st-butik .hero-img{border-radius:999px 999px var(--r) var(--r)}
`,
	"izlog": `.st-izlog .card{background:var(--soft);border-color:transparent}
.st-izlog .sec:nth-of-type(even){background:var(--paper)}
.st-izlog .grid .g{border-radius:var(--r);overflow:hidden}
`,
	"noc": `.st-noc .btn{border-radius:999px}
.st-noc .card{background:var(--soft);border-color:transparent}
`,
	"ekran": `.st-ekran h1{background:linear-gradient(90deg,var(--ink),var(--acc2));-webkit-background-clip:text;background-clip:text;color:transparent}
.st-ekran .card{background:var(--soft)}
.st-ekran .sec:nth-of-type(even){background:var(--paper)}
.st-ekran .sec{border-top:1px solid var(--line)}
`,
	"luksuz": `.st-luksuz h2::after{content:"";display:block;width:40px;height:1px;background:var(--acc);margin-top:.55em}
.st-luksuz .btn{border-radius:0;letter-spacing:.1em;text-transform:uppercase;font-size:.82rem}
.st-luksuz .card{background:var(--soft)}
`,
}

const gCSSBase = `*,*::before,*::after{box-sizing:border-box}
html{-webkit-text-size-adjust:100%;scroll-behavior:smooth}
@media (prefers-reduced-motion:reduce){html{scroll-behavior:auto}*{transition:none!important;animation:none!important}}
body{margin:0;background:var(--paper);color:var(--ink);font:17px/1.6 var(--fb);font-feature-settings:"kern"}
img{max-width:100%;height:auto;display:block}
a{color:inherit;text-underline-offset:.18em}
a:focus-visible,button:focus-visible,input:focus-visible,select:focus-visible,textarea:focus-visible{outline:3px solid var(--acc);outline-offset:2px}
h1,h2,h3,h4{font-family:var(--fh);font-weight:var(--hw);letter-spacing:var(--ht);line-height:1.12;margin:0 0 .5em;text-wrap:balance}
h1{font-size:clamp(2.3rem,6.2vw,4.4rem)}
h2{font-size:clamp(1.75rem,3.6vw,2.6rem)}
h3{font-size:1.2rem}
p{margin:0 0 1em}
.wrap{width:min(1120px,100% - 40px);margin:0 auto}
.narrow{width:min(720px,100% - 40px)}
.skip{position:absolute;left:-999px;top:8px;background:var(--ink);color:var(--paper);padding:8px 12px;border-radius:6px;z-index:50}.skip:focus{left:8px}
.sec{padding:clamp(56px,9vw,104px) 0;scroll-margin-top:64px}
.sec:nth-of-type(even){background:var(--soft)}
section[id]{scroll-margin-top:64px}

/* header */
.top{position:sticky;top:0;z-index:20;background:color-mix(in srgb,var(--paper) 92%,transparent);backdrop-filter:saturate(1.4) blur(10px);-webkit-backdrop-filter:saturate(1.4) blur(10px);border-bottom:1px solid var(--line)}
.top .wrap{display:flex;align-items:center;gap:18px;min-height:64px}
.brand{display:flex;align-items:center;gap:10px;text-decoration:none;font-family:var(--fh);font-weight:var(--hw);font-size:1.15rem;letter-spacing:var(--ht);margin-right:auto}
.brand img{width:40px;height:40px;object-fit:contain;border-radius:calc(var(--r)/2)}
.menu{display:flex;gap:22px}
.menu a{text-decoration:none;font-size:.95rem;color:var(--muted);padding:6px 0;border-bottom:2px solid transparent}
.menu a:hover{color:var(--ink);border-bottom-color:var(--acc)}
.top-r{display:flex;align-items:center;gap:10px}
.script{font-size:.8rem;font-weight:700;letter-spacing:.04em;text-decoration:none;border:1px solid var(--line);border-radius:999px;padding:4px 10px;color:var(--muted)}
.script:hover{color:var(--ink);border-color:var(--ink)}
.burger{display:none;width:42px;height:42px;border:1px solid var(--line);border-radius:var(--r);background:transparent;cursor:pointer;flex-direction:column;justify-content:center;align-items:center;gap:5px;padding:0}
.burger span{display:block;width:18px;height:2px;background:var(--ink);transition:transform .2s,opacity .2s}
.burger[aria-expanded=true] span:nth-child(1){transform:translateY(7px) rotate(45deg)}.burger[aria-expanded=true] span:nth-child(2){opacity:0}.burger[aria-expanded=true] span:nth-child(3){transform:translateY(-7px) rotate(-45deg)}
@media (max-width:860px){
 .menu{position:absolute;left:0;right:0;top:100%;flex-direction:column;gap:0;background:var(--paper);border-bottom:1px solid var(--line);padding:8px 20px 16px;display:none}
 .menu.open{display:flex}.menu a{padding:12px 0;border-bottom:1px solid var(--line);color:var(--ink);font-size:1.05rem}
 .burger{display:flex}.top-r .btn.sm{display:none}
}

/* buttons */
.btn{display:inline-flex;align-items:center;justify-content:center;gap:8px;min-height:48px;padding:0 24px;border-radius:var(--r);background:var(--acc);color:var(--acc-ink);font-weight:700;text-decoration:none;border:2px solid var(--acc);cursor:pointer;font-size:1rem;transition:filter .15s}
.btn:hover{filter:brightness(.92)}
.btn.sm{min-height:38px;padding:0 16px;font-size:.9rem}
.btn.ghost{background:transparent;color:var(--ink);border-color:var(--line)}
.btn.ghost:hover{border-color:var(--ink);filter:none}

/* hero */
.hero{padding:clamp(40px,7vw,96px) 0 clamp(48px,8vw,104px)}
.hero .wrap{display:grid;grid-template-columns:1.05fr .95fr;gap:clamp(28px,5vw,64px);align-items:center}
.hero-type .wrap{grid-template-columns:1fr}
.hero-type .hero-txt{max-width:820px}
.hero .firm{font-weight:700;color:var(--acc2-t);margin:-.2em 0 1em;font-size:1.05rem}
.lead{font-size:clamp(1.08rem,1.6vw,1.25rem);color:var(--muted);max-width:36em}
.acts{display:flex;flex-wrap:wrap;gap:12px;margin:28px 0 22px}
.facts{color:var(--muted);font-size:.95rem;margin:0}
.now[hidden]{display:none}.now{display:inline-flex;align-items:center;gap:8px;font-size:.9rem;font-weight:700;margin:0 0 18px;padding:6px 12px;border-radius:999px;background:var(--soft)}
.now::before{content:"";width:9px;height:9px;border-radius:50%;background:#9aa0a6}
.now.open::before{background:#1f9d55;box-shadow:0 0 0 4px rgba(31,157,85,.18)}
.hero-img img[style*=object-position],.pic img[style*=object-position]{object-fit:cover}
.hero-img[style*="aspect-ratio:auto"] img,.pic[style*="aspect-ratio:auto"] img{height:auto}
.hero-img{margin:0;aspect-ratio:4/5;border-radius:var(--r);overflow:hidden;background:var(--soft)}
.hero-img img{width:100%;height:100%;object-fit:cover}
@media (max-width:860px){.hero .wrap{grid-template-columns:1fr}.hero-img{aspect-ratio:4/3;order:-1}}

/* placeholders (only in the panel's preview) */
.ph{display:flex;align-items:center;justify-content:center;background:repeating-linear-gradient(135deg,color-mix(in srgb,var(--acc) 10%,var(--paper)) 0 14px,color-mix(in srgb,var(--acc) 4%,var(--paper)) 14px 28px);color:color-mix(in srgb,var(--acc) 70%,var(--ink));font-size:.9rem;font-weight:600;text-align:center;padding:16px}
.ph-box,.ph-note{border:2px dashed color-mix(in srgb,var(--acc) 40%,var(--line));border-radius:var(--r);padding:22px;color:var(--muted);text-align:center}

/* about */
.split{display:grid;grid-template-columns:1.1fr .9fr;gap:clamp(28px,5vw,72px);align-items:center}
@media (max-width:860px){.split{grid-template-columns:1fr}}
.pic{margin:0;aspect-ratio:4/3;border-radius:var(--r);overflow:hidden}.pic img{width:100%;height:100%;object-fit:cover}
.chips{list-style:none;padding:0;margin:18px 0 0;display:flex;flex-wrap:wrap;gap:8px}
.chips li{padding:6px 12px;border:1px solid color-mix(in srgb,var(--acc2) 35%,var(--line));border-radius:999px;font-size:.9rem;background:var(--paper)}

/* prices */
.head{max-width:640px;margin-bottom:28px}.head p{color:var(--muted)}
.cat{font-size:1.05rem;margin:34px 0 4px;color:var(--acc2-t);font-family:var(--fb);font-weight:800;letter-spacing:0}
.prices{list-style:none;padding:0;margin:0;columns:2;column-gap:56px}
@media (max-width:760px){.prices{columns:1}}
.prices li{break-inside:avoid;display:flex;flex-wrap:wrap;align-items:baseline;gap:0 10px;padding:14px 0;border-bottom:1px solid var(--line)}
.prices .n{font-weight:700}
.prices .d{flex:1;min-width:24px;border-bottom:2px dotted color-mix(in srgb,var(--muted) 45%,transparent);transform:translateY(-.3em)}
.prices .p{font-weight:700;font-variant-numeric:tabular-nums;white-space:nowrap}
.prices small{flex-basis:100%;color:var(--muted);font-size:.9rem}

/* catalogue */
.cards{list-style:none;padding:0;margin:0 0 8px;display:grid;grid-template-columns:repeat(auto-fill,minmax(240px,1fr));gap:20px}
.card{background:var(--paper);border:1px solid var(--line);border-radius:var(--r);overflow:hidden;display:flex;flex-direction:column}
.card img,.card-ph{aspect-ratio:4/3;width:100%;object-fit:cover}
.card-ph{display:flex;align-items:center;justify-content:center;font-family:var(--fh);font-size:3rem;color:var(--acc);background:color-mix(in srgb,var(--acc) 10%,var(--paper))}
.card-b{padding:16px 18px 18px;display:flex;flex-direction:column;flex:1}
.card-b h4{font-size:1.1rem;margin:0 0 6px}.card-b p{color:var(--muted);font-size:.93rem;margin:0 0 12px}
.card-f{margin-top:auto;display:flex;align-items:center;justify-content:space-between;gap:10px}
.add{font:inherit;font-size:.85rem;font-weight:700;border:1px solid var(--line);background:transparent;border-radius:999px;padding:6px 12px;cursor:pointer;color:var(--ink)}
.add:hover,.add.on{border-color:var(--acc);color:var(--acc)}
.tag{align-self:flex-start;font-size:.75rem;font-weight:700;color:var(--acc2-t);margin-bottom:6px}
.filt{display:flex;flex-wrap:wrap;gap:8px;margin:0 0 22px}
.filt button{font:inherit;font-size:.9rem;font-weight:600;padding:8px 16px;border-radius:999px;border:1px solid var(--line);background:var(--paper);color:var(--ink);cursor:pointer}
.filt button.on{background:var(--ink);color:var(--paper);border-color:var(--ink)}
.card[hidden]{display:none}

/* gallery */
.grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(220px,1fr));gap:10px;margin-top:24px}
.g{aspect-ratio:1;overflow:hidden;border-radius:calc(var(--r)/1.5);display:block}
.g.ph{display:flex}.g img{width:100%;height:100%;object-fit:cover;transition:transform .4s}.g:hover img{transform:scale(1.04)}

/* team, reviews, questions (0.33.0) */
.posts{list-style:none;padding:0;margin:0;display:grid;grid-template-columns:repeat(auto-fill,minmax(280px,1fr));gap:24px}
.posts .card a{display:flex;flex-direction:column;height:100%;color:inherit;text-decoration:none}.posts .card img{width:100%;aspect-ratio:16/9;object-fit:cover;display:block}
.posts .pb{padding:16px 18px 20px;display:flex;flex-direction:column;gap:6px;flex:1}.posts time,.post time{color:var(--acc2-t);font-weight:700;font-size:.85rem}.posts h3{margin:0;font-size:1.25rem}.posts p{margin:0;color:var(--muted);font-size:.95rem}
.posts .more{margin-top:auto;padding-top:8px;font-weight:700;color:var(--acc)}.posts .card a:hover h3{text-decoration:underline}
.blog .all{margin-top:24px;text-align:center}
.blogp .blog .head h1{font-size:clamp(2rem,5vw,3.2rem)}
.post .back{margin:0 0 18px}.post .back a{color:var(--muted)}.post h1{font-size:clamp(2rem,5vw,3.2rem);margin:.2em 0 .3em}.post .lead{font-size:1.2rem;color:var(--muted)}
.post-img{width:100%;border-radius:var(--r);margin:24px 0}.post-body{font-size:1.08rem;line-height:1.75}.post-body h2{margin:1.6em 0 .5em;font-size:1.5rem}.post-body ul{padding-left:1.2em}
.post-nav{display:flex;justify-content:space-between;gap:16px;margin-top:48px;padding-top:20px;border-top:1px solid var(--line)}.post-nav .nx{margin-left:auto;text-align:right}
.works{list-style:none;padding:0;margin:0;display:grid;grid-template-columns:repeat(auto-fill,minmax(280px,1fr));gap:24px}
.works .card img,.works .card .card-ph{width:100%;aspect-ratio:4/3;object-fit:cover}.works .card img{display:block}
.works .wb{padding:16px 18px 20px}.works h3{margin:0 0 6px;font-size:1.2rem}.works .wm{margin:0 0 6px;color:var(--acc2-t);font-weight:700;font-size:.85rem}.works p{color:var(--muted);font-size:.95rem;margin:0}
.works .wl{display:inline-block;margin-top:10px;font-weight:700;color:var(--acc)}
.works .card[hidden]{display:none}
.team{list-style:none;padding:0;margin:0;display:grid;grid-template-columns:repeat(auto-fill,minmax(220px,1fr));gap:26px}
.team img,.team .card-ph{width:100%;aspect-ratio:1;object-fit:cover;border-radius:var(--r);margin-bottom:14px}
.team h3{margin:0 0 2px;font-size:1.15rem}.team .role{color:var(--acc2-t);font-weight:700;font-size:.92rem;margin:0 0 6px}.team p{color:var(--muted);font-size:.95rem}
.reviews{list-style:none;padding:0;margin:0;display:grid;grid-template-columns:repeat(auto-fill,minmax(280px,1fr));gap:20px}
.reviews figure{margin:0;height:100%;background:var(--paper);border:1px solid var(--line);border-radius:var(--r);padding:22px;display:flex;flex-direction:column;gap:12px}
.stars{color:var(--acc2-t);letter-spacing:2px;font-size:1.05rem}.stars span{opacity:.25}
.reviews blockquote{margin:0;font-family:var(--fh);font-size:1.08rem;line-height:1.5;flex:1}
.reviews figcaption{font-weight:700;font-size:.92rem}.reviews figcaption span{font-weight:400;color:var(--muted)}
.faq{margin-top:20px;border-top:1px solid var(--line)}
.faq details{border-bottom:1px solid var(--line)}
.faq summary{cursor:pointer;list-style:none;padding:18px 36px 18px 0;font-weight:700;position:relative}
.faq summary::-webkit-details-marker{display:none}
.faq summary::after{content:"+";position:absolute;right:4px;top:50%;transform:translateY(-50%);font-size:1.4rem;color:var(--acc2-t);font-weight:400}
.faq details[open] summary::after{content:"–"}
.faq details>div{padding:0 0 16px;color:var(--muted)}

/* calendar of busy days */
.cal{display:grid;grid-template-columns:repeat(auto-fit,minmax(260px,1fr));gap:24px;margin-top:20px}
.cal h3{font-family:var(--fb);font-weight:800;letter-spacing:0;font-size:1rem;margin:0 0 8px;text-transform:capitalize}
.cal table{width:100%;border-collapse:collapse;text-align:center;font-variant-numeric:tabular-nums}
.cal th{font-size:.75rem;color:var(--muted);font-weight:700;padding:4px 0}
.cal td{padding:3px}
.cal td span{display:block;padding:8px 0;border-radius:6px;background:var(--paper);border:1px solid var(--line)}
.cal td.x span{background:transparent;color:var(--muted);text-decoration:line-through;border-color:transparent}
.cal td.past span{opacity:.35}
.cal td.today span{border-color:var(--acc);font-weight:800}
.legend{font-size:.85rem;color:var(--muted);margin-top:14px;display:flex;align-items:center;gap:8px}
.legend span{display:inline-block;width:14px;height:14px;border-radius:4px;border:1px solid var(--line);background:var(--paper)}.legend .busy{background:transparent;border-style:dashed}

/* form */
.moba-forma{margin-top:24px;display:grid;gap:4px}
.moba-forma p{margin:0 0 12px}
.moba-forma label{font-weight:600;font-size:.95rem}
.moba-forma input:not([type=checkbox]):not([type=radio]),.moba-forma select,.moba-forma textarea{width:100%;font:inherit;padding:12px 14px;border:1px solid color-mix(in srgb,var(--ink) 22%,transparent);border-radius:calc(var(--r)/1.5);background:var(--paper);color:var(--ink);margin-top:6px}
.moba-forma textarea{min-height:120px;resize:vertical}
.moba-forma button{justify-self:start;min-height:50px;padding:0 28px;border:0;border-radius:var(--r);background:var(--acc);color:var(--acc-ink);font:inherit;font-weight:700;cursor:pointer}
.moba-poslato{font-size:1rem}

/* contact */
.info{display:grid;grid-template-columns:auto 1fr;gap:10px 22px;margin:0 0 28px}
.info dt{color:var(--muted);font-size:.92rem}.info dd{margin:0;font-weight:600}
.hours{border-collapse:collapse;width:100%;max-width:420px;font-variant-numeric:tabular-nums}
.hours th,.hours td{text-align:left;padding:8px 0;border-bottom:1px solid var(--line);font-weight:500}
.hours td{text-align:right}
.hours tr.today th,.hours tr.today td{font-weight:800;color:var(--acc2-t)}
.note{color:var(--muted);font-size:.92rem;margin-top:12px}
.map{margin:0}.map-box{border-radius:var(--r);overflow:hidden;border:1px solid var(--line);background:var(--soft) center/cover no-repeat}
.map-box iframe{display:block;width:100%;aspect-ratio:3/2;border:0}
.map-acts{display:flex;flex-wrap:wrap;gap:8px;margin-top:12px}
.map figcaption{font-size:.75rem;color:var(--muted);margin-top:6px}
.map.ph{aspect-ratio:3/2;border-radius:var(--r)}

/* footer, phone bar */
.foot{border-top:3px solid var(--acc2);background:color-mix(in srgb,var(--acc2) 16%,var(--paper));padding:36px 0 110px;font-size:.92rem;color:var(--ink)}
.foot .wrap{display:flex;flex-wrap:wrap;justify-content:space-between;gap:20px}
.foot b{color:var(--ink);font-family:var(--fh);font-weight:var(--hw);font-size:1.1rem}
.foot-r{text-align:right}.made{font-size:.8rem;opacity:.75}
.dock{display:none}
@media (max-width:760px){
 .dock{display:flex;position:fixed;left:10px;right:10px;bottom:10px;z-index:30;background:var(--ink);border-radius:calc(var(--r) + 6px);padding:6px;gap:6px;box-shadow:0 10px 30px rgba(0,0,0,.22)}
 .dock a{flex:1;text-align:center;color:var(--paper);text-decoration:none;font-weight:700;font-size:.9rem;padding:12px 4px;border-radius:var(--r)}
 .dock a.main{background:var(--acc);color:var(--acc-ink);flex:1.6}
 .foot-r{text-align:left}
}

/* ---- styles ---- */
/* Klasika: quiet, a thin rule under headings, italic lead */
.st-klasika h2::after{content:"";display:block;width:48px;height:2px;background:var(--acc2);margin-top:.45em}
.st-klasika .lead{font-family:var(--fh);font-style:normal}
.st-klasika .hero-img{border-radius:999px 999px var(--r) var(--r)}
/* Moderno: big type, the accent as a block */
.st-moderno h1{font-size:clamp(2.6rem,7.4vw,5.4rem);line-height:1.02}
.st-moderno .hero-type h1{max-width:13ch}
.st-moderno h2{position:relative;padding-left:22px}
.st-moderno h2::before{content:"";position:absolute;left:0;top:.18em;bottom:.18em;width:8px;background:var(--acc2)}
.st-moderno .sec:nth-of-type(even){background:var(--paper)}
.st-moderno .sec{border-top:1px solid var(--line)}
.st-moderno .prices li{padding:16px 0}
/* Gostoprimstvo: centred headings, a dark price list like a menu board */
.st-gostoprimstvo h2{text-align:center}.st-gostoprimstvo .split h2{text-align:left}
.st-gostoprimstvo .head{margin:0 auto 28px;text-align:center}
.st-gostoprimstvo .usluge.cenovnik{background:var(--ink);color:var(--paper)}
.st-gostoprimstvo .prices{columns:1;max-width:760px;margin:0 auto}
.st-gostoprimstvo .usluge.cenovnik .head p,.st-gostoprimstvo .usluge.cenovnik small{color:color-mix(in srgb,var(--paper) 70%,transparent)}
.st-gostoprimstvo .usluge.cenovnik .prices li{border-color:color-mix(in srgb,var(--paper) 18%,transparent)}
.st-gostoprimstvo .usluge.cenovnik .d{border-color:color-mix(in srgb,var(--paper) 35%,transparent)}
.st-gostoprimstvo .usluge.cenovnik .cat{color:var(--acc2-t);text-align:center;font-family:var(--fh);font-style:italic;font-weight:500;font-size:1.4rem}
.st-gostoprimstvo .hero{border-bottom:1px solid var(--line)}
.st-gostoprimstvo .hero-img{border-radius:0;box-shadow:14px 14px 0 color-mix(in srgb,var(--acc2) 45%,transparent)}
.st-gostoprimstvo .galerija h2{margin-bottom:0}
/* Proslava: round, bright, the accent behind the hero */
.st-proslava .btn{border-radius:999px}
.st-proslava .hero{position:relative;overflow:hidden}
.st-proslava .hero::before{content:"";position:absolute;width:min(60vw,640px);aspect-ratio:1;border-radius:50%;background:radial-gradient(circle at 30% 30%,color-mix(in srgb,var(--acc2) 40%,transparent),transparent 65%);right:-12%;top:-18%;z-index:-1}
.st-proslava h1{font-size:clamp(2.1rem,5.6vw,3.9rem)}
.st-proslava .card{border-radius:var(--r);box-shadow:0 8px 24px color-mix(in srgb,var(--acc) 12%,transparent);border-color:transparent}
.st-proslava .chips li{background:color-mix(in srgb,var(--acc) 10%,var(--paper));border-color:transparent}
`

// gJS: the menu on phones, "open now", today's hours, the calendar of busy
// days and "add to the request" in the catalogue. Plain JavaScript.
const gJS = `(function(){
var b=document.querySelector('.burger'),m=document.getElementById('meni');
if(b&&m){b.addEventListener('click',function(){var o=m.classList.toggle('open');b.setAttribute('aria-expanded',o)});m.addEventListener('click',function(e){if(e.target.tagName==='A'){m.classList.remove('open');b.setAttribute('aria-expanded','false')}})}
var lg=document.documentElement.lang,cyr=lg==='sr-Cyrl',en=lg==='en';function T(l,c,e){return en&&e?e:cyr?c:l}
// the time in Serbia, whatever the visitor's clock
function nowRS(){var p={};try{new Intl.DateTimeFormat('en-GB',{timeZone:'Europe/Belgrade',weekday:'short',hour:'2-digit',minute:'2-digit',hourCycle:'h23',year:'numeric',month:'2-digit',day:'2-digit'}).formatToParts(new Date()).forEach(function(x){p[x.type]=x.value})}catch(e){var d=new Date();return{day:(d.getDay()+6)%7,min:d.getHours()*60+d.getMinutes(),ymd:d.toISOString().slice(0,10)}}
 return{day:['Mon','Tue','Wed','Thu','Fri','Sat','Sun'].indexOf(p.weekday),min:(+p.hour)*60+(+p.minute),ymd:p.year+'-'+p.month+'-'+p.day}}
var N=nowRS();
function ranges(s){return(s||'').split(',').map(function(r){var a=r.trim().split('-');if(a.length!==2)return null;var f=function(x){var q=x.split(':');return(+q[0])*60+(+q[1])};return[f(a[0]),f(a[1])]}).filter(function(x){return x&&!isNaN(x[0])&&!isNaN(x[1])})}
var now=document.querySelector('.now[data-sati]');
if(now){try{var H=JSON.parse(now.getAttribute('data-sati'));var today=ranges(H[N.day]),open=null;today.forEach(function(r){if(N.min>=r[0]&&N.min<r[1])open=r});
 var hm=function(x){return Math.floor(x/60)+':'+('0'+x%60).slice(-2)};
 if(open){var all=H.every(function(x){return(x||'').trim()==='00:00-24:00'});now.textContent=all?T('Otvoreno non-stop','Отворено нон-стоп','Open 24/7'):open[1]>=1440&&open[0]===0?T('Otvoreno ceo dan','Отворено цео дан','Open all day'):T('Otvoreno do ','Отворено до ','Open until ')+hm(open[1]);now.className='now open';now.hidden=false}
 else{var next=null;for(var i=0;i<7&&!next;i++){var d=(N.day+i)%7;ranges(H[d]).forEach(function(r){if(!next&&(i>0||r[0]>N.min))next=[i,r[0]]})}
  if(next){now.textContent=T('Zatvoreno · otvaramo ','Затворено · отварамо ','Closed · we open ')+(next[0]===0?T('danas u ','данас у ','today at '):next[0]===1?T('sutra u ','сутра у ','tomorrow at '):'')+(next[0]>1?T(['ponedeljak','utorak','sredu','četvrtak','petak','subotu','nedelju'][(N.day+next[0])%7],['понедељак','уторак','среду','четвртак','петак','суботу','недељу'][(N.day+next[0])%7],['on Monday','on Tuesday','on Wednesday','on Thursday','on Friday','on Saturday','on Sunday'][(N.day+next[0])%7])+T(' u ',' у ',' at '):'')+hm(next[1]);now.hidden=false}}
}catch(e){}}
var tr=document.querySelector('.hours tr[data-d="'+N.day+'"]');if(tr)tr.className='today';
// busy days
var cal=document.querySelector('.cal[data-zauzeto]');
if(cal){var busy=[];try{busy=JSON.parse(cal.getAttribute('data-zauzeto'))||[]}catch(e){}
 var isBusy=function(ymd){for(var i=0;i<busy.length;i++)if(ymd>=busy[i][0]&&ymd<busy[i][1])return true;return false};
 var months=en?['January','February','March','April','May','June','July','August','September','October','November','December']:cyr?['јануар','фебруар','март','април','мај','јун','јул','август','септембар','октобар','новембар','децембар']:['januar','februar','mart','april','maj','jun','jul','avgust','septembar','oktobar','novembar','decembar'];
 var dn=en?['Mo','Tu','We','Th','Fr','Sa','Su']:cyr?['По','Ут','Ср','Че','Пе','Су','Не']:['Po','Ut','Sr','Če','Pe','Su','Ne'];
 var y=+N.ymd.slice(0,4),mo=+N.ymd.slice(5,7)-1,html='';
 for(var k=0;k<2;k++){var yy=y+Math.floor((mo+k)/12),mm=(mo+k)%12,first=(new Date(Date.UTC(yy,mm,1)).getUTCDay()+6)%7,len=new Date(Date.UTC(yy,mm+1,0)).getUTCDate();
  html+='<div><h3>'+months[mm]+' '+yy+'</h3><table><tr>'+dn.map(function(d){return'<th>'+d+'</th>'}).join('')+'</tr><tr>';
  for(var c=0;c<first;c++)html+='<td></td>';
  for(var d=1;d<=len;d++){var ymd=yy+'-'+('0'+(mm+1)).slice(-2)+'-'+('0'+d).slice(-2),cls=[];if(ymd<N.ymd)cls.push('past');if(isBusy(ymd))cls.push('x');if(ymd===N.ymd)cls.push('today');
   html+='<td class="'+cls.join(' ')+'"><span>'+d+'</span></td>';if((first+d)%7===0&&d<len)html+='</tr><tr>'}
  html+='</tr></table></div>'}
 cal.innerHTML=html}
// "add to the request": the name goes into the form's largest text field
document.addEventListener('click',function(e){var a=e.target.closest&&e.target.closest('[data-dodaj]');if(!a)return;var f=document.querySelector('.upit textarea');if(!f)return;
 var n=a.getAttribute('data-dodaj'),l=f.value.split('\n').filter(Boolean),i=l.indexOf(n);if(i<0){l.push(n);a.classList.add('on');a.textContent=T('Dodato ✓','Додато ✓','Added ✓')}else{l.splice(i,1);a.classList.remove('on');a.textContent=T('Dodaj u upit','Додај у упит','Add to the enquiry')}f.value=l.join('\n')});
// the catalogue's categories
document.addEventListener('click',function(e){var f=e.target.closest&&e.target.closest('.filt [data-kat]');if(!f)return;var k=f.getAttribute('data-kat'),box=f.closest('section');
 box.querySelectorAll('.filt button').forEach(function(x){x.classList.toggle('on',x===f)});box.querySelectorAll('.card[data-kat]').forEach(function(c){c.hidden=!!k&&c.getAttribute('data-kat')!==k})});
var y2=document.querySelector('[data-god]');if(y2)y2.textContent=new Date().getFullYear();
})();`
