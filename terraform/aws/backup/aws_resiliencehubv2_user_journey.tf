resource "aws_resiliencehubv2_user_journey" "pike" {
  name       = "pike"
  system_arn = "arn:aws:iam::123456789012:role/pike"
}
