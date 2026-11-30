resource "aws_bedrockagentcore_workload_identity" "pike" {
  name = "pike"
  tags = {
    pike = "permissions"
  }
}
