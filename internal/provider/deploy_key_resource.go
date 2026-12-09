package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"codeberg.org/mvdkleijn/forgejo-sdk/forgejo/v4"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ resource.Resource                 = &deployKeyResource{}
	_ resource.ResourceWithConfigure    = &deployKeyResource{}
	_ resource.ResourceWithModifyPlan   = &deployKeyResource{}
	_ resource.ResourceWithUpgradeState = &deployKeyResource{}
)

// deployKeyResource is the resource implementation.
type deployKeyResource struct {
	client *forgejo.Client
}

// deployKeyResourceModel maps the resource schema data.
// https://pkg.go.dev/codeberg.org/mvdkleijn/forgejo-sdk/forgejo/v4#DeployKey
type deployKeyResourceModel struct {
	Repository   types.String `tfsdk:"repository"`
	RepositoryID types.Int64  `tfsdk:"repository_id"`
	KeyID        types.Int64  `tfsdk:"key_id"`
	Key          types.String `tfsdk:"key"`
	URL          types.String `tfsdk:"url"`
	Title        types.String `tfsdk:"title"`
	Fingerprint  types.String `tfsdk:"fingerprint"`
	Created      types.String `tfsdk:"created_at"`
	ReadOnly     types.Bool   `tfsdk:"read_only"`
}

func (m *deployKeyResourceModel) from(k *forgejo.DeployKey) {
	m.KeyID = types.Int64Value(k.ID)
	m.Key = types.StringValue(k.Key)
	m.URL = types.StringValue(k.URL)
	m.Title = types.StringValue(k.Title)
	m.Fingerprint = types.StringValue(k.Fingerprint)
	m.Created = types.StringValue(k.Created.Format(time.RFC3339))
	m.ReadOnly = types.BoolValue(k.ReadOnly)
}

// Metadata returns the resource type name.
func (r *deployKeyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_deploy_key"
}

// Schema defines the schema for the resource.
func (r *deployKeyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Forgejo deploy key resource.",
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
			"key_id": schema.Int64Attribute{
				Description: "Numeric identifier of the deploy key.",
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"key": schema.StringAttribute{
				Description: "Armored SSH key. Trailing newlines must be removed (e.g. using trimspace() function).",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"url": schema.StringAttribute{
				Description: "URL of the deploy key.",
				Computed:    true,
			},
			"title": schema.StringAttribute{
				Description: "Title of the deploy key.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"fingerprint": schema.StringAttribute{
				Description: "Fingerprint of the deploy key.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"created_at": schema.StringAttribute{
				Description: "Time at which the deploy key was created.",
				Computed:    true,
			},
			"read_only": schema.BoolAttribute{
				Description: "Does the key have only read access?",
				Required:    true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.RequiresReplace(),
				},
			},
		},
	}
}

// Configure adds the provider configured client to the resource.
func (r *deployKeyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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
func (r *deployKeyResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	modifyPlanRepositoryRef(ctx, r.client, req, resp)
}

// UpgradeState adds `repository` to state written before schema version 1.
func (r *deployKeyResource) UpgradeState(_ context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{
		0: upgradeParentRefState(fillRepositoryName(r.client)),
	}
}

// Create creates the resource and sets the initial Terraform state.
func (r *deployKeyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	defer un(trace(ctx, "Create deploy key resource"))

	var data deployKeyResourceModel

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

	tflog.Info(ctx, "Create deploy key", map[string]any{
		"user":      owner,
		"repo":      repo,
		"title":     data.Title.ValueString(),
		"key":       data.Key.ValueString(),
		"read_only": data.ReadOnly.ValueBool(),
	})

	// Generate API request body from plan
	opts := forgejo.CreateKeyOption{
		Title:    data.Title.ValueString(),
		Key:      data.Key.ValueString(),
		ReadOnly: data.ReadOnly.ValueBool(),
	}

	// Validate API request body
	// err := opts.Validate()
	// if err != nil {
	// 	resp.Diagnostics.AddError("Input validation error", err.Error())

	// 	return
	// }

	// Use Forgejo client to create new deploy key
	key, res, err := r.client.CreateDeployKey(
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
			case 404:
				msg = fmt.Sprintf(
					"Repository with owner %s and name %s not found: %s",
					owner,
					repo,
					err,
				)
			case 422:
				msg = fmt.Sprintf("Input validation error: %s", err)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to create deploy key", msg)

		return
	}

	// Map response body to model
	data.from(key)

	data.Repository = repositoryRefValue(data.Repository, rep)
	data.RepositoryID = types.Int64Value(rep.ID)

	// Save data into Terraform state
	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Read refreshes the Terraform state with the latest data.
func (r *deployKeyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	defer un(trace(ctx, "Read deploy key resource"))

	var data deployKeyResourceModel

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

	tflog.Info(ctx, "Read deploy key", map[string]any{
		"user":   owner,
		"repo":   repo,
		"key_id": data.KeyID.ValueInt64(),
	})

	// Use Forgejo client to get deploy key
	key, res, err := r.client.GetDeployKey(
		owner,
		repo,
		data.KeyID.ValueInt64(),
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
					"Deploy key with user %s repo %s and id %d not found: %s",
					owner,
					repo,
					data.KeyID.ValueInt64(),
					err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to read deploy key", msg)

		return
	}

	// Map response body to model
	data.from(key)

	data.Repository = repositoryRefValue(data.Repository, rep)
	data.RepositoryID = types.Int64Value(rep.ID)

	// Save data into Terraform state
	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Update updates the resource and sets the updated Terraform state on success.
func (r *deployKeyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	defer un(trace(ctx, "Update deploy key resource"))

	/*
	 * Deploy keys can not be updated in-place. All writable attributes other
	 * than 'repository' have 'RequiresReplace' plan modifier set, so the only
	 * update is a repository that was renamed or transferred. The key itself
	 * is unchanged, but its URL follows the repository.
	 */

	var data deployKeyResourceModel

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

	tflog.Info(ctx, "Read deploy key", map[string]any{
		"user":   owner,
		"repo":   repo,
		"key_id": data.KeyID.ValueInt64(),
	})

	// Use Forgejo client to get deploy key
	key, res, err := r.client.GetDeployKey(
		owner,
		repo,
		data.KeyID.ValueInt64(),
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
					"Deploy key with user %s repo %s and id %d not found: %s",
					owner,
					repo,
					data.KeyID.ValueInt64(),
					err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to update deploy key", msg)

		return
	}

	// Map response body to model
	data.from(key)
	data.Repository = repositoryRefValue(data.Repository, rep)
	data.RepositoryID = types.Int64Value(rep.ID)

	// Save data into Terraform state
	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Delete deletes the resource and removes the Terraform state on success.
func (r *deployKeyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	defer un(trace(ctx, "Delete deploy key resource"))

	var data deployKeyResourceModel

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
		// The repository is gone, and the deploy key with it
		return
	}
	owner, repo := rep.Owner.UserName, rep.Name

	tflog.Info(ctx, "Delete deploy key", map[string]any{
		"owner":  owner,
		"repo":   repo,
		"key_id": data.KeyID.ValueInt64(),
	})

	// Use Forgejo client to delete existing deploy key
	res, err := r.client.DeleteDeployKey(
		owner,
		repo,
		data.KeyID.ValueInt64(),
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
			case 403:
				msg = fmt.Sprintf(
					"Deploy key with owner %s repo %s and id %d forbidden: %s",
					owner,
					repo,
					data.KeyID.ValueInt64(),
					err,
				)
			case 404:
				msg = fmt.Sprintf(
					"Deploy key with owner %s repo %s and id %d not found: %s",
					owner,
					repo,
					data.KeyID.ValueInt64(),
					err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to delete deploy key", msg)

		return
	}
}

// NewDeployKeyResource is a helper function to simplify the provider implementation.
func NewDeployKeyResource() resource.Resource {
	return &deployKeyResource{}
}
