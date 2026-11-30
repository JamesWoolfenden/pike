resource "aws_appsync_channel_namespace" "pike" {
  api_id = "pike"
  name   = "pike"
  tags = {
    pike = "permissions"
  }
}
