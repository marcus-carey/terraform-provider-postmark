## Postmark Terraform Provider

This is a terraform provider for Postmark Account Management such as servers, senders, domains, and templates.

This provider uses the Postmark API facilitated by the community library [Postmark Golang](https://github.com/mrz1836/postmark) by [Mr. Z](https://github.com/mrz1836).

### Supported Resources/DataSources
- [x] Server [resource.tf](examples/resources/postmark_server/resource.tf)
- [x] Sender Signatures [resource.tf](examples/resources/postmark_sender_signature/resource.tf)
- [x] Domains [resource.tf](examples/resources/postmark_domain/resource.tf)
- [x] Webhooks [resource.tf](examples/resources/postmark_webhook/resource.tf)
- [x] Server token (ephemeral) [ephemeral-resource.tf](examples/ephemeral-resources/postmark_server_token/ephemeral-resource.tf)

### Keeping server tokens out of state

Postmark creates a server's first API token along with the server, and `postmark_server`
saves its tokens in `api_tokens`, so they end up in Terraform state. To keep them out (Terraform 1.10+):

1. Set `store_api_tokens = false` on the `postmark_server`. `api_tokens` is then null.
2. Read the token during apply with the `postmark_server_token` ephemeral resource, and pass it
   only to an ephemeral context, such as a write-only argument (Terraform 1.11+): AWS Secrets
   Manager's `secret_string_wo`, Google Secret Manager's `secret_data_wo`, or any other secret
   store's write-only argument. The example above uses AWS.

A server imported with `terraform import` has its tokens in state until the next apply.
The `postmark_server` data source and `postmark_webhook`'s `server_api_token` still store a token in state.

### Roadmap
- [ ] Templates
- [ ] Message Streams
- [ ] Triggers: Inbound Rules
- [ ] Block that will verify domain DKIM and Return Path on an interval using verify endpoints

## Developing Locally

### Prerequisites

* [Golang 1.18+](https://go.dev/dl)
* [Terraform 1.3.1+](https://www.terraform.io/downloads)

### ⚙️ Building the provider

Execute the build file of the provider.

```bash
make install
```

💡 A file named `~/.terraform.d/plugins/marcus.carey/terraform/postmark/1.0/${OS_ARCH}/terraform-provider-postmark` will be created. This is your custom provider.

### ⏯ Playing with the provider

1. Enter the `examples` directory.

```bash
cd examples
```

2. Create a `terraform.tfvars` file with the following content:

```hcl
postmark_account_token = "POSTMARK_ACCOUNT_TOKEN"
existing_server_id = "EXISTING_POSTMARK_SERVER_ID"
```

3. Initialize the provider plugins.

```bash
terraform init
```

4. Check the execution plan.

```bash
terraform plan
```

5.  🚀 Apply the changes.

```bash
terraform apply --auto-approve
```