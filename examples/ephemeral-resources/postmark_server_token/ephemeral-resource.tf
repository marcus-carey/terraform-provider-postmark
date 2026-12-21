# Create a server whose API token never lands in Terraform state, and store the token
# in Google Secret Manager through a write-only argument.
resource "postmark_server" "app" {
  name             = "app"
  track_opens      = false
  track_links      = "None"
  store_api_tokens = false
}

ephemeral "postmark_server_token" "app" {
  server_id = postmark_server.app.id
}

resource "google_secret_manager_secret_version" "app_postmark" {
  secret                 = google_secret_manager_secret.app_postmark.id
  secret_data_wo         = ephemeral.postmark_server_token.app.token
  secret_data_wo_version = 1 # bump to write the token again
}
