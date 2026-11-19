"""Lažni Cloudflare API za probu infra/cloudflare (samo ono što koriste OpenTofu
provider i instaliraj.sh): zone i DNS zapisi. Stanje je u JSON fajlu, da bi
proba mogla da ga menja i čita. Pokretanje: python3 lazni_cloudflare.py PORT STANJE.json"""
import json, sys, uuid, datetime, threading
from http.server import ThreadingHTTPServer, BaseHTTPRequestHandler
from urllib.parse import urlparse, parse_qs

PORT, STANJE = int(sys.argv[1]), sys.argv[2]
LOCK = threading.Lock()
ZONE = {"mobaweb.net": "zzzznet0000000000000000000000001", "mobaweb.rs": "zzzzrs00000000000000000000000002"}
TOKEN = "lazni-token-za-probu"

def ucitaj():
    with open(STANJE) as f:
        return json.load(f)

def sacuvaj(s):
    with open(STANJE, "w") as f:
        json.dump(s, f, indent=1)

def sada():
    return datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.%fZ")

def zona_obj(ime, zid):
    return {"id": zid, "name": ime, "status": "active", "paused": False, "type": "full",
            "development_mode": 0, "name_servers": ["a.ns.cloudflare.com", "b.ns.cloudflare.com"],
            "original_name_servers": [], "original_registrar": None, "original_dnshost": None,
            "created_on": "2026-01-01T00:00:00Z", "modified_on": "2026-01-01T00:00:00Z",
            "activated_on": "2026-01-01T00:00:00Z", "vanity_name_servers": [],
            "account": {"id": "acc0000000000000000000000000001", "name": "MJ"},
            "owner": {"id": None, "name": None, "type": "user"},
            "meta": {"cdn_only": False, "custom_certificate_quota": 0, "dns_only": False,
                     "foundation_dns": False, "page_rule_quota": 3, "phishing_detected": False, "step": 2},
            "permissions": [], "plan": {"id": "free", "name": "Free Website", "price": 0, "currency": "USD",
                     "frequency": "", "is_subscribed": True, "can_subscribe": False,
                     "legacy_id": "free", "legacy_discount": False, "externally_managed": False},
            "tenant": {"id": None, "name": None}, "tenant_unit": {"id": None}}

def zapis_izlaz(r, zid):
    o = {"id": r["id"], "zone_id": zid, "zone_name": [k for k, v in ZONE.items() if v == zid][0],
         "name": r["name"], "type": r["type"], "content": r.get("content", ""), "proxied": r.get("proxied", False),
         "proxiable": r["type"] in ("A", "AAAA", "CNAME"), "ttl": r.get("ttl", 1),
         "comment": r.get("comment"), "tags": r.get("tags", []), "settings": r.get("settings", {}),
         "meta": {}, "created_on": r["created_on"], "modified_on": r["modified_on"]}
    if r["type"] == "CAA":
        d = r["data"]
        o["data"] = {"flags": d.get("flags", 0), "tag": d["tag"], "value": d["value"]}
        o["content"] = '%d %s "%s"' % (d.get("flags", 0), d["tag"], d["value"])
    if r["type"] in ("MX",):
        o["priority"] = r.get("priority", 10)
    return o

class H(BaseHTTPRequestHandler):
    def log_message(self, f, *a):
        sys.stderr.write("cf: %s %s\n" % (self.command, self.path))

    def posalji(self, rezultat, kod=200, info=None, greska=None):
        telo = {"success": greska is None, "errors": [] if greska is None else [{"code": 1000, "message": greska}],
                "messages": [], "result": rezultat}
        if info is not None:
            telo["result_info"] = info
        b = json.dumps(telo).encode()
        self.send_response(kod)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(b)))
        self.end_headers()
        self.wfile.write(b)

    def telo(self):
        n = int(self.headers.get("Content-Length") or 0)
        return json.loads(self.rfile.read(n) or b"{}")

    def obradi(self):
        if self.headers.get("Authorization") != "Bearer " + TOKEN:
            return self.posalji(None, 403, greska="Invalid API Token")
        u = urlparse(self.path)
        q = {k: v[0] for k, v in parse_qs(u.query).items()}
        p = [x for x in u.path.split("/") if x]
        if p[:2] == ["client", "v4"]:
            p = p[2:]
        with LOCK:
            s = ucitaj()
            if p == ["user", "tokens", "verify"]:
                return self.posalji({"id": "t", "status": "active"})
            if p == ["zones"] and self.command == "GET":
                ime = q.get("name", "")
                z = [zona_obj(i, zid) for i, zid in ZONE.items() if not ime or i == ime]
                return self.posalji(z, info={"page": 1, "per_page": 20, "count": len(z), "total_count": len(z), "total_pages": 1})
            if len(p) == 2 and p[0] == "zones" and self.command == "GET":
                for i, zid in ZONE.items():
                    if zid == p[1]:
                        return self.posalji(zona_obj(i, zid))
                return self.posalji(None, 404, greska="zone not found")
            if len(p) >= 3 and p[0] == "zones" and p[2] == "dns_records":
                zid = p[1]
                zapisi = s.setdefault(zid, [])
                if len(p) == 3 and self.command == "GET":
                    r = [zapis_izlaz(x, zid) for x in zapisi
                         if (not q.get("type") or x["type"] == q["type"]) and (not q.get("name") or x["name"] == q["name"])]
                    return self.posalji(r, info={"page": 1, "per_page": 100, "count": len(r), "total_count": len(r), "total_pages": 1})
                if len(p) == 3 and self.command == "POST":
                    t = self.telo()
                    r = {k: t[k] for k in ("name", "type", "content", "proxied", "ttl", "comment", "tags", "data", "priority") if k in t}
                    r["id"] = uuid.uuid4().hex
                    r["created_on"] = r["modified_on"] = sada()
                    zapisi.append(r)
                    sacuvaj(s)
                    return self.posalji(zapis_izlaz(r, zid))
                if len(p) == 4:
                    nadjen = [x for x in zapisi if x["id"] == p[3]]
                    if not nadjen:
                        return self.posalji(None, 404, greska="Record does not exist.")
                    r = nadjen[0]
                    if self.command == "GET":
                        return self.posalji(zapis_izlaz(r, zid))
                    if self.command in ("PUT", "PATCH"):
                        t = self.telo()
                        if self.command == "PUT":
                            for k in ("content", "proxied", "comment", "tags", "data", "priority", "settings"):
                                r.pop(k, None)
                        for k in ("name", "type", "content", "proxied", "ttl", "comment", "tags", "data", "priority"):
                            if k in t:
                                r[k] = t[k]
                        r["modified_on"] = sada()
                        sacuvaj(s)
                        return self.posalji(zapis_izlaz(r, zid))
                    if self.command == "DELETE":
                        zapisi.remove(r)
                        sacuvaj(s)
                        return self.posalji({"id": r["id"]})
            return self.posalji(None, 404, greska="nepoznata putanja " + self.path)

    do_GET = do_POST = do_PUT = do_PATCH = do_DELETE = obradi

ThreadingHTTPServer(("127.0.0.1", PORT), H).serve_forever()
