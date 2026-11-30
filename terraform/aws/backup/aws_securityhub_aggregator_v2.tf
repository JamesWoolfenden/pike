resource "aws_securityhub_aggregator_v2" "pike" {
  region_linking_mode = "pike"
  tags = {
    pike = "permissions"
  }
}
