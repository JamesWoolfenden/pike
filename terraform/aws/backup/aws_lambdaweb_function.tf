resource "aws_lambdaweb_function" "pike" {
  function_name = "pike"
  tags = {
    pike = "permissions"
  }
}
