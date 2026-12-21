package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mrz1836/postmark"
)

var (
	_ ephemeral.EphemeralResource              = &serverTokenEphemeralResource{}
	_ ephemeral.EphemeralResourceWithConfigure = &serverTokenEphemeralResource{}
)

func NewServerTokenEphemeralResource() ephemeral.EphemeralResource {
	return &serverTokenEphemeralResource{}
}

type serverTokenEphemeralResource struct {
	client *postmark.Client
}

type serverTokenModel struct {
	ServerID types.String `tfsdk:"server_id"`
	Token    types.String `tfsdk:"token"`
}

func (r *serverTokenEphemeralResource) Metadata(_ context.Context, req ephemeral.MetadataRequest, resp *ephemeral.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_server_token"
}

func (r *serverTokenEphemeralResource) Schema(_ context.Context, _ ephemeral.SchemaRequest, resp *ephemeral.SchemaResponse) {
	description := "Reads a server's API token with the account token. Ephemeral: the token is never " +
		"saved in Terraform state or a plan file, so it can only be passed to another ephemeral " +
		"context, such as a provider block or a write-only argument. Requires Terraform 1.10 or later."

	resp.Schema = schema.Schema{
		Description:         description,
		MarkdownDescription: description,
		Attributes: map[string]schema.Attribute{
			"server_id": schema.StringAttribute{
				Required:            true,
				Description:         "ID of the server.",
				MarkdownDescription: "ID of the server.",
			},
			"token": schema.StringAttribute{
				Computed:            true,
				Sensitive:           true,
				Description:         "The server's first API token.",
				MarkdownDescription: "The server's first API token.",
			},
		},
	}
}

func (r *serverTokenEphemeralResource) Configure(_ context.Context, req ephemeral.ConfigureRequest, resp *ephemeral.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*postmark.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Ephemeral Resource Configure Type",
			fmt.Sprintf("Expected *postmark.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	r.client = client
}

func (r *serverTokenEphemeralResource) Open(ctx context.Context, req ephemeral.OpenRequest, resp *ephemeral.OpenResponse) {
	var data serverTokenModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	serverID := TypeStringToInt64(data.ServerID)
	if serverID <= 0 {
		resp.Diagnostics.AddAttributeError(
			path.Root("server_id"),
			"Invalid server ID",
			fmt.Sprintf("%q is not a Postmark server ID.", data.ServerID.ValueString()),
		)
		return
	}

	server, err := r.client.GetServer(ctx, serverID)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read server %d, got error: %s", serverID, err))
		return
	}

	if len(server.APITokens) == 0 {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Server %d has no API tokens.", serverID))
		return
	}

	data.Token = types.StringValue(server.APITokens[0])

	resp.Diagnostics.Append(resp.Result.Set(ctx, &data)...)
}
