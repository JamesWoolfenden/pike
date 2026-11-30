resource "aws_cloudfront_distribution_tenant" "pike" {
  distribution_id = "pike"
  name            = "pike"
  tags = {
    pike = "permissions"
  }
}
