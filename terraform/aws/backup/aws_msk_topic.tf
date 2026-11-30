resource "aws_msk_topic" "pike" {
  cluster_arn        = "arn:aws:iam::123456789012:role/pike"
  name               = "pike"
  partition_count    = 1
  replication_factor = 1
}
