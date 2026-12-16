# AWS011: permissions that run code on instances as their role.

resource "aws_iam_policy" "ssm_all" {
  name = "ssm-all"
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect   = "Allow"
      Action   = ["ssm:SendCommand"]
      Resource = "*"
    }]
  })
}

resource "aws_iam_policy" "document_only" {
  name = "document-only"
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect = "Allow"
      Action = ["ssm:SendCommand"]
      Resource = [
        "arn:aws:ssm:us-east-1::document/AWS-RunShellScript",
        "arn:aws:ec2:us-east-1:111111111111:instance/*",
      ]
    }]
  })
}

resource "aws_iam_policy" "tag_scoped" {
  name = "tag-scoped"
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Action    = ["ssm:StartSession"]
      Resource  = "*"
      Condition = { StringEquals = { "ssm:resourceTag/team" = "platform" } }
    }]
  })
}

resource "aws_iam_policy" "specific_instance" {
  name = "specific-instance"
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect   = "Allow"
      Action   = ["ssm:StartSession"]
      Resource = "arn:aws:ec2:us-east-1:111111111111:instance/i-0123456789abcdef0"
    }]
  })
}

resource "aws_iam_policy" "association_combo" {
  name = "association-combo"
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect   = "Allow"
        Action   = ["ssm:CreateDocument"]
        Resource = "arn:aws:ssm:us-east-1:111111111111:document/ops-*"
      },
      {
        Effect   = "Allow"
        Action   = ["ssm:CreateAssociation"]
        Resource = "arn:aws:ssm:us-east-1:111111111111:document/ops-*"
      },
    ]
  })
}
