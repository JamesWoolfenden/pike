resource "aws_bedrock_enforced_guardrail_configuration" "pike" {
  guardrail_arn     = "arn:aws:iam::123456789012:role/pike"
  guardrail_version = "pike"
}
