package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"codeberg.org/mvdkleijn/forgejo-sdk/forgejo/v4"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ resource.Resource                 = &repositoryRunnerResource{}
	_ resource.ResourceWithConfigure    = &repositoryRunnerResource{}
	_ resource.ResourceWithModifyPlan   = &repositoryRunnerResource{}
	_ resource.ResourceWithUpgradeState = &repositoryRunnerResource{}
)

// repositoryRunnerResource is the resource implementation.
type repositoryRunnerResource struct {
	client *forgejo.Client
}

// repositoryRunnerResourceModel maps the resource schema data.
type repositoryRunnerResourceModel struct {
	Repository   types.String `tfsdk:"repository"`
	RepositoryID types.Int64  `tfsdk:"repository_id"`
	Owner        types.String `tfsdk:"owner"`
	Token        types.String `tfsdk:"token"`
}

// setRepository records the repository the registration token belongs to.
func (m *repositoryRunnerResourceModel) setRepository(rep *forgejo.Repository) {
	m.Repository = repositoryRefValue(m.Repository, rep)
	m.RepositoryID = types.Int64Value(rep.ID)
	m.Owner = types.StringValue(rep.Owner.UserName)
}

// Metadata returns the resource type name.
func (r *repositoryRunnerResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_repository_runner"
}

// Schema defines the schema for the resource.
func (r *repositoryRunnerResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Forgejo repository Actions runner registration token. " +
			"Fetches a registration token at repository scope on create and stores it in state. " +
			"The token is single-use: pass it to a runner daemon to register. " +
			"Tokens are not re-fetched on read or revoked on delete — taint the resource to obtain a fresh token.",
		Version: 1,

		Attributes: map[string]schema.Attribute{
			"repository": schema.StringAttribute{
				Description: repositoryRefDescription,
				Required:    true,
			},
			"repository_id": schema.Int64Attribute{
				Description: repositoryIDDescription,
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"owner": schema.StringAttribute{
				Description: "Owner of the repository.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"token": schema.StringAttribute{
				Description: "Runner registration token. Hand to a runner daemon (e.g. via Kubernetes secret or systemd EnvironmentFile).",
				Computed:    true,
				Sensitive:   true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

// Configure adds the provider configured client to the resource.
func (r *repositoryRunnerResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*providerData)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf(
				"Expected *providerData, got: %T. Please report this issue to the provider developers.",
				req.ProviderData,
			),
		)

		return
	}

	r.client = client.Client
}

// ModifyPlan tells a renamed repository (update in place) from a different
// repository (replace) when `repository` changes. `owner` keeps its state
// value otherwise, so it is planned as unknown when the name changes.
func (r *repositoryRunnerResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	modifyPlanRepositoryRef(ctx, r.client, req, resp, "owner")
}

// UpgradeState adds `repository_id` to state written before schema version 1.
func (r *repositoryRunnerResource) UpgradeState(_ context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{
		0: upgradeParentRefState(fillRepositoryID(r.client)),
	}
}

// Create creates the resource and sets the initial Terraform state.
func (r *repositoryRunnerResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	defer un(trace(ctx, "Create repository runner resource"))

	var data repositoryRunnerResourceModel

	diags := req.Plan.Get(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	rep, diags := plannedRepository(ctx, r.client, data.Repository, data.RepositoryID)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	owner, repo := rep.Owner.UserName, rep.Name

	tflog.Info(ctx, "Create repository runner", map[string]any{
		"owner": owner,
		"repo":  repo,
	})

	token, res, err := r.client.GetRepoActionRunnerRegistrationToken(owner, repo)
	if err != nil {
		var msg string
		if res == nil {
			msg = fmt.Sprintf("Unknown error with nil response: %s", err)
		} else {
			tflog.Error(ctx, "Error", map[string]any{
				"status": res.Status,
			})

			switch res.StatusCode {
			case 403:
				msg = fmt.Sprintf(
					"Repository runner token for %s/%s forbidden (token needs write:repository scope): %s",
					owner, repo, err,
				)
			case 404:
				msg = fmt.Sprintf(
					"Repository %s/%s not found: %s",
					owner, repo, err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to create repository runner registration token", msg)

		return
	}

	data.setRepository(rep)
	data.Token = types.StringValue(token.Token)

	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Read refreshes the Terraform state with the latest data.
// The registration token endpoint always returns a fresh token, so we cannot
// verify the stored token without rotating it; Read keeps the token and only
// refreshes the reference to the repository, which may have been renamed or
// transferred.
func (r *repositoryRunnerResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	defer un(trace(ctx, "Read repository runner resource"))

	var data repositoryRunnerResourceModel
	diags := req.State.Get(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	rep, found, diags := currentRepository(ctx, r.client, data.Repository, data.RepositoryID)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if found {
		data.setRepository(rep)
	} else {
		// Forgejo v15 returns 404 instead of 403 for resources the token
		// can't see, so a missing repository is not proof that it is gone.
		// The token cannot be verified either way: keep the state as it is.
		tflog.Warn(ctx, "Repository of runner registration token not found (or not visible to the configured token), keeping state", map[string]any{
			"repository": data.Repository.ValueString(),
		})
	}

	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Update refreshes the reference to the repository after it was renamed or
// transferred. No token is fetched: the one in state stays valid, and a
// `repository` that names a different repository replaces the resource
// instead (see ModifyPlan).
func (r *repositoryRunnerResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	defer un(trace(ctx, "Update repository runner resource"))

	var data repositoryRunnerResourceModel
	diags := req.Plan.Get(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	rep, diags := plannedRepository(ctx, r.client, data.Repository, data.RepositoryID)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data.setRepository(rep)

	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Delete removes the resource from state. The Forgejo API does not expose
// token revocation, so this is a no-op on the server.
func (r *repositoryRunnerResource) Delete(ctx context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
	defer un(trace(ctx, "Delete repository runner resource"))

	tflog.Warn(ctx, "Deleting repository runner registration token from Terraform state. "+
		"The Forgejo API does not support revoking tokens; the token may still be valid until it expires upstream.")
}

// NewRepositoryRunnerResource is a helper function to simplify the provider implementation.
func NewRepositoryRunnerResource() resource.Resource {
	return &repositoryRunnerResource{}
}
