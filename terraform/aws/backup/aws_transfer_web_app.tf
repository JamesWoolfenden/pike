resource "aws_transfer_web_app" "pike" {

  tags = {
    pike = "permissions"
  }
  identity_provider_details {
  }
}
