resource "aws_bedrockagentcore_policy_engine" "pike" {
  name = "pike"
  tags = {
    pike = "permissions"
  }
}
