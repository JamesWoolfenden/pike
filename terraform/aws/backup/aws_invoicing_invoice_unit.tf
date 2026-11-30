resource "aws_invoicing_invoice_unit" "pike" {
  invoice_receiver = "pike"
  name             = "pike"
  tags = {
    pike = "permissions"
  }
}
