package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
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
	_ resource.Resource                 = &collaboratorResource{}
	_ resource.ResourceWithConfigure    = &collaboratorResource{}
	_ resource.ResourceWithImportState  = &collaboratorResource{}
	_ resource.ResourceWithModifyPlan   = &collaboratorResource{}
	_ resource.ResourceWithUpgradeState = &collaboratorResource{}
)

// collaboratorResource is the resource implementation.
type collaboratorResource struct {
	client *forgejo.Client
}

// collaboratorResourceModel maps the resource schema data.
type collaboratorResourceModel struct {
	Repository   types.String `tfsdk:"repository"`
	RepositoryID types.Int64  `tfsdk:"repository_id"`
	User         types.String `tfsdk:"user"`
	Permission   types.String `tfsdk:"permission"`
}

// Metadata returns the resource type name.
func (r *collaboratorResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_collaborator"
}

// Schema defines the schema for the resource.
func (r *collaboratorResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Forgejo collaborator resource.",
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
			"user": schema.StringAttribute{
				Description: "Username of the collaborator.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"permission": schema.StringAttribute{
				Description: "Repository permissions of the collaborator. Allowed values: `read`, `write`, `admin`.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.OneOf(
						"read",
						"write",
						"admin",
					),
				},
			},
		},
	}
}

// Configure adds the provider configured client to the resource.
func (r *collaboratorResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// ImportState implements resource.ResourceWithImportState.
// ImportState is called when importing an existing resource.
// The import ID format is: owner:repo:user
// Example: terraform import forgejo_collaborator.example my-org:my-repo:john.
func (r *collaboratorResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	defer un(trace(ctx, "Import collaborator resource"))

	// Parse the import ID (format: owner:repo:user)
	parts := strings.Split(req.ID, ":")
	if len(parts) != 3 {
		resp.Diagnostics.AddError(
			"Invalid import ID format",
			fmt.Sprintf("Expected format 'owner:repo:user', got: %s", req.ID),
		)
		return
	}

	owner := parts[0]
	repoName := parts[1]
	username := parts[2]

	tflog.Info(ctx, "Importing collaborator", map[string]any{
		"owner": owner,
		"repo":  repoName,
		"user":  username,
	})

	// Get repository information to obtain the numeric ID
	repo, diags := plannedRepository(ctx, r.client, types.StringValue(fmt.Sprintf("%s/%s", owner, repoName)), types.Int64Null())
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Get collaborator permission
	perms, res, err := r.client.CollaboratorPermission(owner, repoName, username)
	if err != nil {
		if res != nil {
			tflog.Error(ctx, "Error fetching collaborator", map[string]any{
				"status": res.Status,
			})
		}

		var msg string
		if res != nil {
			switch res.StatusCode {
			case 404:
				msg = fmt.Sprintf("Collaborator %s not found in repository %s/%s", username, owner, repoName)
			case 403:
				msg = fmt.Sprintf("Not authorized to access collaborator %s in repository %s/%s", username, owner, repoName)
			default:
				msg = fmt.Sprintf("Error fetching collaborator: %s", err)
			}
		} else {
			msg = fmt.Sprintf("Error fetching collaborator: %s", err)
		}
		resp.Diagnostics.AddError("Unable to import collaborator", msg)
		return
	}

	// Initialize state model with fetched data
	data := collaboratorResourceModel{
		Repository:   types.StringValue(repo.FullName),
		RepositoryID: types.Int64Value(repo.ID),
		User:         types.StringValue(username),
		Permission:   types.StringValue(string(perms.Permission)),
	}

	// Save the imported state
	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, "Collaborator imported successfully", map[string]any{
		"repository":    repo.FullName,
		"repository_id": repo.ID,
		"user":          username,
		"permission":    perms.Permission,
	})
}

// ModifyPlan tells a renamed repository (update in place) from a different
// repository (replace) when `repository` changes.
func (r *collaboratorResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	modifyPlanRepositoryRef(ctx, r.client, req, resp)
}

// UpgradeState adds `repository` to state written before schema version 1.
func (r *collaboratorResource) UpgradeState(_ context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{
		0: upgradeParentRefState(fillRepositoryName(r.client)),
	}
}

// Create creates the resource and sets the initial Terraform state.
func (r *collaboratorResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	defer un(trace(ctx, "Create collaborator resource"))

	var data collaboratorResourceModel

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

	tflog.Info(ctx, "Create collaborator", map[string]any{
		"owner":        owner,
		"repo":         repo,
		"collaborator": data.User.ValueString(),
		"permission":   data.Permission.ValueString(),
	})

	// Generate API request body from plan
	am := forgejo.AccessMode(data.Permission.ValueString())
	opts := forgejo.AddCollaboratorOption{Permission: &am}

	// Validate API request body
	err := opts.Validate()
	if err != nil {
		resp.Diagnostics.AddError("Input validation error", err.Error())

		return
	}

	// Use Forgejo client to add new collaborator
	accessMu.Lock()
	res, err := r.client.AddCollaborator(
		owner,
		repo,
		data.User.ValueString(),
		opts,
	)
	accessMu.Unlock()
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
					"Collaborator with user %s repo %s and name %s forbidden: %s",
					owner,
					repo,
					data.User.String(),
					err,
				)
			case 404:
				msg = fmt.Sprintf(
					"Collaborator with user %s repo %s and name %s not found: %s",
					owner,
					repo,
					data.User.String(),
					err,
				)
			case 422:
				msg = fmt.Sprintf("Input validation error: %s", err)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to create collaborator", msg)

		return
	}

	data.Repository = repositoryRefValue(data.Repository, rep)
	data.RepositoryID = types.Int64Value(rep.ID)

	// Save data into Terraform state
	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Read refreshes the Terraform state with the latest data.
func (r *collaboratorResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	defer un(trace(ctx, "Read collaborator resource"))

	var data collaboratorResourceModel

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

	tflog.Info(ctx, "Read collaborator", map[string]any{
		"owner":        owner,
		"repo":         repo,
		"collaborator": data.User.ValueString(),
	})

	// Use Forgejo client to get collaborator permission
	perms, res, err := r.client.CollaboratorPermission(
		owner,
		repo,
		data.User.ValueString(),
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
					"Collaborator with user %s repo %s and name %s forbidden: %s",
					owner,
					repo,
					data.User.String(),
					err,
				)
			case 404:
				msg = fmt.Sprintf(
					"Collaborator with user %s repo %s and name %s not found: %s",
					owner,
					repo,
					data.User.String(),
					err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to read collaborator", msg)

		return
	}

	// Map response body to model
	data.Permission = types.StringValue(string(perms.Permission))

	data.Repository = repositoryRefValue(data.Repository, rep)
	data.RepositoryID = types.Int64Value(rep.ID)

	// Save data into Terraform state
	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Update updates the resource and sets the updated Terraform state on success.
func (r *collaboratorResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	defer un(trace(ctx, "Update collaborator resource"))

	var data collaboratorResourceModel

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

	tflog.Info(ctx, "Update collaborator", map[string]any{
		"owner":        owner,
		"repo":         repo,
		"collaborator": data.User.ValueString(),
		"permission":   data.Permission.ValueString(),
	})

	// Generate API request body from plan
	am := forgejo.AccessMode(data.Permission.ValueString())
	opts := forgejo.AddCollaboratorOption{Permission: &am}

	// Validate API request body
	err := opts.Validate()
	if err != nil {
		resp.Diagnostics.AddError("Input validation error", err.Error())

		return
	}

	// Use Forgejo client to update existing collaborator
	accessMu.Lock()
	res, err := r.client.AddCollaborator(
		owner,
		repo,
		data.User.ValueString(),
		opts,
	)
	accessMu.Unlock()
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
					"Collaborator with user %s repo %s and name %s forbidden: %s",
					owner,
					repo,
					data.User.String(),
					err,
				)
			case 404:
				msg = fmt.Sprintf(
					"Collaborator with user %s repo %s and name %s not found: %s",
					owner,
					repo,
					data.User.String(),
					err,
				)
			case 422:
				msg = fmt.Sprintf("Input validation error: %s", err)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to update collaborator", msg)

		return
	}

	data.Repository = repositoryRefValue(data.Repository, rep)
	data.RepositoryID = types.Int64Value(rep.ID)

	// Save data into Terraform state
	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Delete deletes the resource and removes the Terraform state on success.
func (r *collaboratorResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	defer un(trace(ctx, "Delete collaborator resource"))

	var data collaboratorResourceModel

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
		// The repository is gone, and the collaborator with it
		return
	}
	owner, repo := rep.Owner.UserName, rep.Name

	tflog.Info(ctx, "Delete collaborator", map[string]any{
		"owner":        owner,
		"repo":         repo,
		"collaborator": data.User.ValueString(),
	})

	// Use Forgejo client to delete existing collaborator
	accessMu.Lock()
	res, err := r.client.DeleteCollaborator(
		owner,
		repo,
		data.User.ValueString(),
	)
	accessMu.Unlock()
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
					"Collaborator with user %s repo %s and name %s not found: %s",
					owner,
					repo,
					data.User.String(),
					err,
				)
			case 422:
				msg = fmt.Sprintf("Input validation error: %s", err)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to delete collaborator", msg)

		return
	}
}

// NewCollaboratorResource is a helper function to simplify the provider implementation.
func NewCollaboratorResource() resource.Resource {
	return &collaboratorResource{}
}
