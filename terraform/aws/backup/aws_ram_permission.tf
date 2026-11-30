resource "aws_ram_permission" "pike" {
  name            = "pike"
  policy_template = "pike"
  resource_type   = "pike"
  tags = {
    pike = "permissions"
  }
}
