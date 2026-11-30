resource "aws_bedrockagentcore_browser_profile" "pike" {
  name = "pike"
  tags = {
    pike = "permissions"
  }
}
