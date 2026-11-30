resource "aws_ecs_daemon" "pike" {
  capacity_provider_arns     = ["pike"]
  daemon_task_definition_arn = "arn:aws:iam::123456789012:role/pike"
  name                       = "pike"
  tags = {
    pike = "permissions"
  }
}
