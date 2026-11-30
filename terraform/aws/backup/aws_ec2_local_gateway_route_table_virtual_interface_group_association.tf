resource "aws_ec2_local_gateway_route_table_virtual_interface_group_association" "pike" {
  local_gateway_route_table_id             = "pike"
  local_gateway_virtual_interface_group_id = "pike"
  tags = {
    pike = "permissions"
  }
}
