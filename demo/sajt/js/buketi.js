/* Ugrađena ponuda (napravljeno skriptom demo/build_demo.py). Ako je u Mobi
   kolekcija „buketi“, sajt prikazuje nju: cene i „ima / nema“ menja vlasnik. */
const KAT = {"svakodnevno": "Za svaki dan", "proslava": "Proslave", "vencanje": "Venčanja", "suvo": "Suvo cveće"};
const BUKETI = [
{
"n": "Nedeljni",
"f": "svakodnevno",
"img": "buket-nedeljni",
"d": "Ono što je te nedelje najlepše. Ne biraš ti, biramo mi.",
"p": "2.200 din",
"t": "sezonski",
"alt": "Rastresit buket sezonskog baštenskog cveća na radnom stolu cvećare"
},
{
"n": "Kuhinjski",
"f": "svakodnevno",
"img": "buket-kuhinjski",
"d": "Nizak, širok, staje na sto i ne smeta razgovoru.",
"p": "1.800 din",
"t": "nizak",
"alt": "Nizak i širok buket kratkih stabljika za kuhinjski sto"
},
{
"n": "Bez povoda",
"f": "svakodnevno",
"img": "buket-bez-povoda",
"d": "Zelenilo i jedna boja. Za ljude koji ne vole gestove.",
"p": "2.600 din",
"t": "suzdržan",
"alt": "Suzdržan buket od eukaliptusa i zelenila sa jednim tamnim cvetom"
},
{
"n": "Božurov",
"f": "proslava",
"img": "buket-bozurov",
"d": "Petnaest božura, ništa drugo. Maj i početak juna.",
"p": "6.400 din",
"t": "sezonski",
"alt": "Buket od petnaest svetloroze božura, neki još zatvoreni"
},
{
"n": "Rođendanski",
"f": "proslava",
"img": "buket-rodjendanski",
"d": "Krupno, visoko, vidi se sa vrata.",
"p": "4.500 din",
"t": "veliki",
"alt": "Krupan i visok rođendanski buket od dalija i gladiola u jakim bojama"
},
{
"n": "Zahvalnica",
"f": "proslava",
"img": "buket-zahvalnica",
"d": "Za profesorku, komšinicu, doktorku. Topao i pristojan.",
"p": "3.200 din",
"t": "poklon",
"alt": "Uredan buket krem ruža i oker hrizantema umotan u papir"
},
{
"n": "Mladin buket",
"f": "vencanje",
"img": "buket-mladin",
"d": "Vezan da se drži jednom rukom celo veče. Proba je besplatna.",
"p": "9.800 din",
"t": "po meri",
"alt": "Beli mladin buket od baštenskih ruža i đurđevka sa trakom"
},
{
"n": "Sto za goste",
"f": "vencanje",
"img": "buket-sto-gosti",
"d": "Nizak aranžman, ne krije lice preko puta. Cena po stolu.",
"p": "3.400 din",
"t": "po stolu",
"alt": "Nizak beli aranžman za svadbeni sto, snimljen u visini stola"
},
{
"n": "Reverni cvet",
"f": "vencanje",
"img": "buket-reverni",
"d": "Za mladoženju i kumove. Pravimo ujutru na dan.",
"p": "900 din",
"t": "komad",
"alt": "Reverni cvet od jednog pupoljka ruže i grančice eukaliptusa"
},
{
"n": "Suvi venac",
"f": "suvo",
"img": "buket-suvi-venac",
"d": "Lavanda, šaš i pamuk. Stoji na vratima godinu dana.",
"p": "3.900 din",
"t": "trajno",
"alt": "Suvi venac od lavande, šaša i čaura pamuka"
},
{
"n": "Snop lavande",
"f": "suvo",
"img": "buket-snop-lavande",
"d": "Iz Bačke, brano u junu. Miris drži dve godine.",
"p": "1.200 din",
"t": "trajno",
"alt": "Snop sušene lavande vezan kanapom"
},
{
"n": "Sušena vaza",
"f": "suvo",
"img": "buket-susena-vaza",
"d": "Bez vode, bez brige. Za kancelariju i za zaboravne.",
"p": "4.200 din",
"t": "trajno",
"alt": "Aranžman od sušenih trava i fizalisa u prigušenim jesenjim tonovima"
}
];
