resource "aws_s3files_mount_target" "pike" {
  file_system_id = "pike"
  subnet_id      = "pike"
}
