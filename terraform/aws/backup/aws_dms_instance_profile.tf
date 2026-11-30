resource "aws_dms_instance_profile" "pike" {

  tags = {
    pike = "permissions"
  }
}
