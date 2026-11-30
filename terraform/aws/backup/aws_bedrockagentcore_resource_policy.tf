resource "aws_bedrockagentcore_resource_policy" "pike" {
  policy       = "{\"Version\":\"2012-10-17\",\"Statement\":[]}"
  resource_arn = "arn:aws:iam::123456789012:role/pike"
}
