resource "aws_ecr_pull_time_update_exclusion" "pike" {
  principal_arn = "arn:aws:iam::123456789012:role/pike"
}
