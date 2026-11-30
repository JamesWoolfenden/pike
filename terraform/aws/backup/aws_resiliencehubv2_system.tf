resource "aws_resiliencehubv2_system" "pike" {
  name = "pike"
  tags = {
    pike = "permissions"
  }
}
