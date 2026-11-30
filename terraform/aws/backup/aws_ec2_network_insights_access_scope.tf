resource "aws_ec2_network_insights_access_scope" "pike" {

  tags = {
    pike = "permissions"
  }
}
