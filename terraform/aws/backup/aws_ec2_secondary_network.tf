resource "aws_ec2_secondary_network" "pike" {
  ipv4_cidr_block = "pike"
  network_type    = "rdma"
  tags = {
    pike = "permissions"
  }
}
