resource "aws_pricingplanmanager_subscription" "pike" {
  plan_family   = "pike"
  plan_tier     = "pike"
  resource_arns = ["pike"]
}
