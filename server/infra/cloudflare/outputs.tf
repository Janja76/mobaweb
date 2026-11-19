output "zapisi" {
  description = "zapisi kojima upravlja OpenTofu"
  value = merge(
    { for k, r in cloudflare_dns_record.zapis : k => "${r.name} ${r.type} ${r.content}" },
    { for k, r in cloudflare_dns_record.caa : k => "${r.name} CAA ${r.data.tag} ${r.data.value}" },
  )
}
