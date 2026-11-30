resource "aws_cloudfront_anycast_ip_list" "pike" {
  ip_count = "3"
  name     = "pike"
  tags = {
    pike = "permissions"
  }
}
