data "cloudflare_zone" "net" {
  filter = { name = var.glavni_domen }
}

data "cloudflare_zone" "rs" {
  filter = { name = var.domen_sajtova }
}

locals {
  zona = {
    net = data.cloudflare_zone.net.zone_id
    rs  = data.cloudflare_zone.rs.zone_id
  }

  # Sivi oblak (DNS only): tunel Mobe nije WebSocket i ne prolazi kroz Cloudflare
  # proxy, a Caddy sam pravi sertifikate. Izuzetak: *.domen_sajtova (samo sajtovi,
  # bez tunela) može kroz proxy za vreme napada (var.zastita_sajtova). ttl 1 = automatski.
  # Ključevi su trajni: skripta po njima uvozi postojeće zapise (imports.tf).
  zapisi = {
    net_koren  = { zona = "net", tip = "A", ime = var.glavni_domen, sadrzaj = var.server_ip, proxy = false }
    net_www    = { zona = "net", tip = "CNAME", ime = "www.${var.glavni_domen}", sadrzaj = var.glavni_domen, proxy = false }
    rs_koren   = { zona = "rs", tip = "A", ime = var.domen_sajtova, sadrzaj = var.server_ip, proxy = false }
    rs_sajtovi = { zona = "rs", tip = "A", ime = "*.${var.domen_sajtova}", sadrzaj = var.server_ip, proxy = var.zastita_sajtova }
  }

  # CAA (kad je var.caa = true): ko sme da izda sertifikat za naše domene.
  # Caddy prvo pita Let's Encrypt, a ako ne uspe, ZeroSSL (CAA oznaka sectigo.com).
  izdavaci = ["letsencrypt.org", "sectigo.com"]
  caa = var.caa ? merge([
    for z, domen in { net = var.glavni_domen, rs = var.domen_sajtova } : merge(
      { for i in local.izdavaci : "${z}_caa_issue_${replace(i, ".", "_")}" => { zona = z, ime = domen, oznaka = "issue", vrednost = i } },
      { for i in local.izdavaci : "${z}_caa_issuewild_${replace(i, ".", "_")}" => { zona = z, ime = domen, oznaka = "issuewild", vrednost = i } },
    )
  ]...) : {}
}

resource "cloudflare_dns_record" "zapis" {
  for_each = local.zapisi

  zone_id = local.zona[each.value.zona]
  type    = each.value.tip
  name    = each.value.ime
  content = each.value.sadrzaj
  proxied = each.value.proxy
  ttl     = 1
  comment = "Moba (OpenTofu)"
}

resource "cloudflare_dns_record" "caa" {
  for_each = local.caa

  zone_id = local.zona[each.value.zona]
  type    = "CAA"
  name    = each.value.ime
  ttl     = 1
  comment = "Moba (OpenTofu)"
  data = {
    flags = 0
    tag   = each.value.oznaka
    value = each.value.vrednost
  }
}
