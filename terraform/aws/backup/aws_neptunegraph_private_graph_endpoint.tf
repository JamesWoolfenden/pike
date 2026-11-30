resource "aws_neptunegraph_private_graph_endpoint" "pike" {
  graph_identifier = "pike"
  vpc_id           = "pike"
}
