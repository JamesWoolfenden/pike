resource "aws_s3files_file_system_policy" "pike" {
  file_system_id = "pike"
  policy         = "{\"Version\":\"2012-10-17\",\"Statement\":[]}"
}
