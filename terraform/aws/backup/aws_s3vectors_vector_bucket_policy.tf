resource "aws_s3vectors_vector_bucket_policy" "pike" {
  policy            = "{\"Version\":\"2012-10-17\",\"Statement\":[]}"
  vector_bucket_arn = "arn:aws:iam::123456789012:role/pike"
}
