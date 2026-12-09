package provider

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"codeberg.org/mvdkleijn/forgejo-sdk/forgejo/v4"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ resource.Resource                 = &repositoryActionSecretResource{}
	_ resource.ResourceWithConfigure    = &repositoryActionSecretResource{}
	_ resource.ResourceWithModifyPlan   = &repositoryActionSecretResource{}
	_ resource.ResourceWithUpgradeState = &repositoryActionSecretResource{}
)

// repositoryActionSecretResource is the resource implementation.
type repositoryActionSecretResource struct {
	client *forgejo.Client
}

// repositoryActionSecretResourceModel maps the resource schema data.
// https://pkg.go.dev/codeberg.org/mvdkleijn/forgejo-sdk/forgejo/v4#CreateSecretOption
type repositoryActionSecretResourceModel struct {
	Repository   types.String `tfsdk:"repository"`
	RepositoryID types.Int64  `tfsdk:"repository_id"`
	Name         types.String `tfsdk:"name"`
	Data         types.String `tfsdk:"data"`
	CreatedAt    types.String `tfsdk:"created_at"`
}

// Metadata returns the resource type name.
func (r *repositoryActionSecretResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_repository_action_secret"
}

// Schema defines the schema for the resource.
func (r *repositoryActionSecretResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Forgejo repository action secret resource.",
		Version:     1,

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
			"name": schema.StringAttribute{
				Description: "Name of the secret.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 30),
				},
			},
			"data": schema.StringAttribute{
				Description: "Data of the secret.",
				Required:    true,
				Sensitive:   true,
			},
			"created_at": schema.StringAttribute{
				Description: "Time at which the secret was created.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

// Configure adds the provider configured client to the resource.
func (r *repositoryActionSecretResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// Prevent panic if the provider has not been configured.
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
// repository (replace) when `repository` changes.
func (r *repositoryActionSecretResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	modifyPlanRepositoryRef(ctx, r.client, req, resp)
}

// UpgradeState adds `repository` to state written before schema version 1.
func (r *repositoryActionSecretResource) UpgradeState(_ context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{
		0: upgradeParentRefState(fillRepositoryName(r.client)),
	}
}

// Create creates the resource and sets the initial Terraform state.
func (r *repositoryActionSecretResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	defer un(trace(ctx, "Create repository action secret resource"))

	var data repositoryActionSecretResourceModel

	// Read Terraform plan data into model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Resolve the repository named by the plan
	rep, diags := plannedRepository(ctx, r.client, data.Repository, data.RepositoryID)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	owner, repo := rep.Owner.UserName, rep.Name

	tflog.Info(ctx, "Create repository action secret", map[string]any{
		"user": owner,
		"repo": repo,
		"name": data.Name.ValueString(),
	})

	// Generate API request body from plan
	opts := forgejo.CreateSecretOption{
		Name: data.Name.ValueString(),
		Data: data.Data.ValueString(),
	}

	// Validate API request body
	err := opts.Validate()
	if err != nil {
		resp.Diagnostics.AddError("Input validation error", err.Error())

		return
	}

	// Use Forgejo client to create new repository action secret
	res, err := r.client.CreateRepoActionSecret(
		owner,
		repo,
		opts,
	)
	if err != nil {
		var msg string
		if res == nil {
			msg = fmt.Sprintf("Unknown error with nil response: %s", err)
		} else {
			tflog.Error(ctx, "Error", map[string]any{
				"status": res.Status,
			})

			switch res.StatusCode {
			case 400:
				msg = fmt.Sprintf("Generic error: %s", err)
			case 404:
				msg = fmt.Sprintf(
					"Repository with owner %s and name %s not found: %s",
					owner,
					repo,
					err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to create repository action secret", msg)

		return
	}

	// Use Forgejo client to get repository action secret
	secret, diags := r.getSecret(
		ctx,
		owner,
		repo,
		&data,
	)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}

	data.CreatedAt = types.StringValue(secret.Created.Format(time.RFC3339))

	data.Repository = repositoryRefValue(data.Repository, rep)
	data.RepositoryID = types.Int64Value(rep.ID)

	// Save data into Terraform state
	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Read refreshes the Terraform state with the latest data.
func (r *repositoryActionSecretResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	defer un(trace(ctx, "Read repository action secret resource"))

	var data repositoryActionSecretResourceModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Resolve the repository the resource belongs to
	rep, found, diags := currentRepository(ctx, r.client, data.Repository, data.RepositoryID)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !found {
		resp.Diagnostics.AddError(
			"Unable to get repository by id",
			fmt.Sprintf(
				"Repository with id %d not found.",
				data.RepositoryID.ValueInt64(),
			),
		)

		return
	}
	owner, repo := rep.Owner.UserName, rep.Name

	// Use Forgejo client to get repository action secret
	secret, diags := r.getSecret(
		ctx,
		owner,
		repo,
		&data,
	)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}

	data.CreatedAt = types.StringValue(secret.Created.Format(time.RFC3339))
	data.Repository = repositoryRefValue(data.Repository, rep)
	data.RepositoryID = types.Int64Value(rep.ID)

	/*
	 * The secret exists, so we re-save the state from the prior state data.
	 * This is to signal to Terraform that the resource still exists without
	 * overriding the user's configuration casing for the name.
	 */
	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Update updates the resource and sets the updated Terraform state on success.
func (r *repositoryActionSecretResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	defer un(trace(ctx, "Update repository action secret resource"))

	var data repositoryActionSecretResourceModel

	// Read Terraform plan data into model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Resolve the repository named by the plan
	rep, diags := plannedRepository(ctx, r.client, data.Repository, data.RepositoryID)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	owner, repo := rep.Owner.UserName, rep.Name

	tflog.Info(ctx, "Update repository action secret", map[string]any{
		"user": owner,
		"repo": repo,
		"name": data.Name.ValueString(),
	})

	// Generate API request body from plan
	opts := forgejo.CreateSecretOption{
		Name: data.Name.ValueString(),
		Data: data.Data.ValueString(),
	}

	// Validate API request body
	err := opts.Validate()
	if err != nil {
		resp.Diagnostics.AddError("Input validation error", err.Error())

		return
	}

	// Use Forgejo client to update repository action secret
	res, err := r.client.CreateRepoActionSecret(
		owner,
		repo,
		opts,
	)
	if err != nil {
		var msg string
		if res == nil {
			msg = fmt.Sprintf("Unknown error with nil response: %s", err)
		} else {
			tflog.Error(ctx, "Error", map[string]any{
				"status": res.Status,
			})

			switch res.StatusCode {
			case 400:
				msg = fmt.Sprintf("Generic error: %s", err)
			case 404:
				msg = fmt.Sprintf(
					"Repository with owner %s and name %s not found: %s",
					owner,
					repo,
					err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to update repository action secret", msg)

		return
	}

	data.Repository = repositoryRefValue(data.Repository, rep)
	data.RepositoryID = types.Int64Value(rep.ID)

	// Save data into Terraform state
	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Delete deletes the resource and removes the Terraform state on success.
func (r *repositoryActionSecretResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	defer un(trace(ctx, "Delete repository action secret resource"))

	var data repositoryActionSecretResourceModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Resolve the repository the resource belongs to
	rep, found, diags := currentRepository(ctx, r.client, data.Repository, data.RepositoryID)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !found {
		// The repository is gone, and the repository action secret with it
		return
	}
	owner, repo := rep.Owner.UserName, rep.Name

	tflog.Info(ctx, "Delete repository action secret", map[string]any{
		"user": owner,
		"repo": repo,
		"name": data.Name.ValueString(),
	})

	// Use Forgejo client to delete repository action secret
	res, err := r.client.DeleteRepoActionSecret(
		owner,
		repo,
		data.Name.ValueString(),
	)
	if err != nil {
		var msg string
		if res == nil {
			msg = fmt.Sprintf("Unknown error with nil response: %s", err)
		} else {
			tflog.Error(ctx, "Error", map[string]any{
				"status": res.Status,
			})

			switch res.StatusCode {
			case 404:
				msg = fmt.Sprintf(
					"Repository action secret with user \"%s\" repo \"%s\" and name %s not found: %s",
					owner,
					repo,
					data.Name.String(),
					err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to delete repository action secret", msg)

		return
	}
}

func (r *repositoryActionSecretResource) getSecret(ctx context.Context, owner, repoName string, data *repositoryActionSecretResourceModel) (*forgejo.Secret, diag.Diagnostics) {
	tflog.Info(ctx, "List repository action secrets", map[string]any{
		"user": owner,
		"repo": repoName,
		"name": data.Name.ValueString(),
	})

	// Use Forgejo client to list repository action secrets
	secrets, res, err := r.client.ListRepoActionSecret(
		owner,
		repoName,
		forgejo.ListRepoActionSecretOption{},
	)
	if err != nil {
		var diags diag.Diagnostics
		var msg string
		if res == nil {
			msg = fmt.Sprintf("Unknown error with nil response: %s", err)
		} else {
			tflog.Error(ctx, "Error", map[string]any{
				"status": res.Status,
			})

			switch res.StatusCode {
			case 404:
				msg = fmt.Sprintf(
					"Repository action secrets with user '%s' and repo '%s' not found: %s",
					owner,
					repoName,
					err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		diags.AddError("Unable to list repository action secrets", msg)

		return nil, diags
	}

	// Search for repository action secrets with given name
	idx := slices.IndexFunc(secrets, func(s *forgejo.Secret) bool {
		return strings.EqualFold(s.Name, data.Name.ValueString())
	})
	if idx == -1 {
		var diags diag.Diagnostics
		diags.AddError(
			"Unable to find repository action secret by name",
			fmt.Sprintf(
				"Repository action secret with user '%s' repo '%s' and name %s not found.",
				owner,
				repoName,
				data.Name.String(),
			),
		)

		return nil, diags
	}

	return secrets[idx], nil
}

// NewRepositoryActionSecretResource is a helper function to simplify the provider implementation.
func NewRepositoryActionSecretResource() resource.Resource {
	return &repositoryActionSecretResource{}
}
