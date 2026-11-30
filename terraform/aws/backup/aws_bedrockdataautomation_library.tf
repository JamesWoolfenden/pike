resource "aws_bedrockdataautomation_library" "pike" {
  name = "pike"
  tags = {
    pike = "permissions"
  }
}
