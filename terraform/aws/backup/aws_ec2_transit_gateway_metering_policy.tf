resource "aws_ec2_transit_gateway_metering_policy" "pike" {
  transit_gateway_id = "pike"
  tags = {
    pike = "permissions"
  }
}
