resource "aws_s3files_access_point" "pike" {
  file_system_id = "pike"
  tags = {
    pike = "permissions"
  }
}
