resource "aws_s3files_file_system" "pike" {
  bucket   = "pike"
  role_arn = "arn:aws:iam::123456789012:role/pike"
  tags = {
    pike = "permissions"
  }
}
