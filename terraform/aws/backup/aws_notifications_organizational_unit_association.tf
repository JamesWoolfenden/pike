resource "aws_notifications_organizational_unit_association" "pike" {
  notification_configuration_arn = "arn:aws:iam::123456789012:role/pike"
  organizational_unit_id         = "pike"
}
