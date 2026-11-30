resource "aws_devopsagent_agent_space" "pike" {
  name = "pike"
  tags = {
    pike = "permissions"
  }
}
