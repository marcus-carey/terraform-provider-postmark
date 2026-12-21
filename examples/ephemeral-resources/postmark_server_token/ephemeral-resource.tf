# Create a server whose API token never lands in Terraform state, and store the token
# in a secret store through a write-only argument (Terraform 1.11+). AWS Secrets Manager
# is shown; Google Secret Manager's secret_data_wo works the same way.
resource "postmark_server" "app" {
  name             = "app"
  track_opens      = false
  track_links      = "None"
  store_api_tokens = false
}

ephemeral "postmark_server_token" "app" {
  server_id = postmark_server.app.id
}

resource "aws_secretsmanager_secret" "app_postmark" {
  name = "app-postmark-server-token"
}

resource "aws_secretsmanager_secret_version" "app_postmark" {
  secret_id                = aws_secretsmanager_secret.app_postmark.id
  secret_string_wo         = ephemeral.postmark_server_token.app.token
  secret_string_wo_version = 1 # bump to write the token again
}
