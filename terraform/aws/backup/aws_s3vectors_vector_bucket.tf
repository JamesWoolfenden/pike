resource "aws_s3vectors_vector_bucket" "pike" {
  vector_bucket_name = "pike"
  tags = {
    pike = "permissions"
  }
}
