# Cloudflare za Mobu, kao kod (OpenTofu). Pokreće se na serveru:
#   sudo bash instaliraj.sh dns            plan: šta bi se promenilo
#   sudo bash instaliraj.sh dns primeni    primena, posle potvrde
# Token se čita iz /etc/moba/cloudflare.env (CLOUDFLARE_API_TOKEN), nikad iz ovih fajlova.
# Stanje je na serveru (/var/lib/moba-infra), a ako se izgubi, skripta ga sama vrati
# uvozom postojećih zapisa. Vidi UPUTSTVO.md, „Cloudflare kao kod“.

terraform {
  required_version = ">= 1.8.0"
  required_providers {
    cloudflare = {
      source  = "cloudflare/cloudflare"
      version = "~> 5.29"
    }
  }
}

# token: CLOUDFLARE_API_TOKEN (skripta ga pročita iz /etc/moba/cloudflare.env)
provider "cloudflare" {}
