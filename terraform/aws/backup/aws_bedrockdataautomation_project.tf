resource "aws_bedrockdataautomation_project" "pike" {
  name = "pike"
  tags = {
    pike = "permissions"
  }
}
