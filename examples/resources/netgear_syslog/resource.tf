resource "netgear_syslog" "this" {
  enabled        = true
  level          = "information"
  remote_enabled = true
  remote_server  = "192.168.0.10"
  remote_port    = 514
}
