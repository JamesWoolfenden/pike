resource "aws_cloudfront_connection_group" "pike" {
  name = "pike"
  tags = {
    pike = "permissions"
  }
}
