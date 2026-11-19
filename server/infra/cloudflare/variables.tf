variable "server_ip" {
  description = "IPv4 adresa servera (skripta je upiše sama)"
  type        = string
  validation {
    condition     = can(cidrhost("${var.server_ip}/32", 0))
    error_message = "server_ip mora biti IPv4 adresa."
  }
}

variable "glavni_domen" {
  description = "domen kapije i sajta o Mobi"
  type        = string
  default     = "mobaweb.net"
}

variable "domen_sajtova" {
  description = "domen pod kojim su sajtovi korisnika (ime.domen)"
  type        = string
  default     = "mobaweb.rs"
}

variable "caa" {
  description = "CAA zapisi: sertifikate za oba domena smeju da izdaju samo Let's Encrypt i ZeroSSL (koje Caddy koristi)"
  type        = bool
  default     = false
}

variable "zastita_sajtova" {
  description = "sajtovi (*.domen_sajtova) idu kroz Cloudflare proxy (narandžast oblak), samo za vreme napada; tuneli i upravljanje ostaju direktno"
  type        = bool
  default     = false
}
