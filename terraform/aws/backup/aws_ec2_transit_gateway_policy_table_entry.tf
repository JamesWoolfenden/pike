resource "aws_ec2_transit_gateway_policy_table_entry" "pike" {
  policy_rule_number              = "pike"
  target_route_table_id           = "pike"
  transit_gateway_policy_table_id = "pike"
}
