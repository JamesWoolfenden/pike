resource "aws_cloudwatch_alarm_mute_rule" "pike" {
  name = "pike"
  tags = {
    pike = "permissions"
  }
}
