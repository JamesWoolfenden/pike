resource "aws_vpclattice_domain_verification" "pike" {
  domain_name = "pike"
  tags = {
    pike = "permissions"
  }
}
