resource "aws_observabilityadmin_dataset_integration" "pike" {
  role_arn = "arn:aws:iam::123456789012:role/pike"
  tags = {
    pike = "permissions"
  }
}
