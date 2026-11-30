resource "aws_bedrockagentcore_memory" "pike" {
  event_expiry_duration = 7
  name                  = "pike"
  tags = {
    pike = "permissions"
  }
}
