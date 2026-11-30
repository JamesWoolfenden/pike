resource "aws_sagemaker_mlflow_app" "pike" {
  artifact_store_uri = "pike"
  name               = "pike"
  role_arn           = "arn:aws:iam::123456789012:role/pike"
  tags = {
    pike = "permissions"
  }
}
