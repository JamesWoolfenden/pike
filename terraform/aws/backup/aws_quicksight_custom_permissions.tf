resource "aws_quicksight_custom_permissions" "pike" {
  custom_permissions_name = "pike"
  tags = {
    pike = "permissions"
  }
  capabilities {
  }
}
