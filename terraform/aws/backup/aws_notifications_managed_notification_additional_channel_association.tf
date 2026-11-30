resource "aws_notifications_managed_notification_additional_channel_association" "pike" {
  channel_arn              = "arn:aws:iam::123456789012:role/pike"
  managed_notification_arn = "arn:aws:iam::123456789012:role/pike"
}
