package provider

import (
	"context"
	"fmt"
	"regexp"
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
	_ resource.Resource                 = &repositoryActionVariableResource{}
	_ resource.ResourceWithConfigure    = &repositoryActionVariableResource{}
	_ resource.ResourceWithImportState  = &repositoryActionVariableResource{}
	_ resource.ResourceWithModifyPlan   = &repositoryActionVariableResource{}
	_ resource.ResourceWithUpgradeState = &repositoryActionVariableResource{}
)

// repositoryActionVariableResource is the resource implementation.
type repositoryActionVariableResource struct {
	client *forgejo.Client
}

// repositoryActionVariableResourceModel maps the resource schema data.
type repositoryActionVariableResourceModel struct {
	Repository   types.String `tfsdk:"repository"`
	RepositoryID types.Int64  `tfsdk:"repository_id"`
	Name         types.String `tfsdk:"name"`
	Value        types.String `tfsdk:"value"`
}

// Metadata returns the resource type name.
func (r *repositoryActionVariableResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_repository_action_variable"
}

// Schema defines the schema for the resource.
func (r *repositoryActionVariableResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Forgejo repository action variable resource.",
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
				Description: "Name of the variable. Must contain only uppercase letters, digits, and underscores, and start with a letter.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.RegexMatches(regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`), "must contain only uppercase letters, digits, and underscores, and start with a letter"),
				},
			},
			"value": schema.StringAttribute{
				Description: "Value of the variable.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
		},
	}
}

// Configure adds the provider configured client to the resource.
func (r *repositoryActionVariableResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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
func (r *repositoryActionVariableResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	modifyPlanRepositoryRef(ctx, r.client, req, resp)
}

// UpgradeState adds `repository` to state written before schema version 1.
func (r *repositoryActionVariableResource) UpgradeState(_ context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{
		0: upgradeParentRefState(fillRepositoryName(r.client)),
	}
}

// Create creates the resource and sets the initial Terraform state.
func (r *repositoryActionVariableResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	defer un(trace(ctx, "Create repository action variable resource"))

	var data repositoryActionVariableResourceModel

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

	tflog.Info(ctx, "Create repository action variable", map[string]any{
		"user":  owner,
		"repo":  repo,
		"name":  data.Name.ValueString(),
		"value": data.Value.ValueString(),
	})

	// Generate API request body from plan
	opts := forgejo.CreateVariableOption{
		Name: data.Name.ValueString(),
		Data: data.Value.ValueString(),
	}

	// Validate API request body
	err := opts.Validate()
	if err != nil {
		resp.Diagnostics.AddError("Input validation error", err.Error())

		return
	}

	// Use Forgejo client to create new repository action variable
	res, err := r.client.CreateRepoActionVariable(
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
			case 409:
				msg = fmt.Sprintf(
					"Variable with name %s already exists: %s",
					data.Name.String(),
					err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to create repository action variable", msg)

		return
	}

	data.Repository = repositoryRefValue(data.Repository, rep)
	data.RepositoryID = types.Int64Value(rep.ID)

	// Save data into Terraform state
	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Read refreshes the Terraform state with the latest data.
func (r *repositoryActionVariableResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	defer un(trace(ctx, "Read repository action variable resource"))

	var data repositoryActionVariableResourceModel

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

	tflog.Info(ctx, "Read repository action variable", map[string]any{
		"user": owner,
		"repo": repo,
		"name": data.Name.ValueString(),
	})

	// Use Forgejo client to get repository action variable
	variable, res, err := r.client.GetRepoActionVariable(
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
					"Repository action variable with user '%s' repo '%s' and name %s not found: %s",
					owner,
					repo,
					data.Name.String(),
					err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to read repository action variable", msg)

		return
	}

	data.Name = types.StringValue(variable.Name)
	data.Value = types.StringValue(variable.Data)

	data.Repository = repositoryRefValue(data.Repository, rep)
	data.RepositoryID = types.Int64Value(rep.ID)

	// Save data into Terraform state
	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Update updates the resource and sets the updated Terraform state on success.
func (r *repositoryActionVariableResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	defer un(trace(ctx, "Update repository action variable resource"))

	var data repositoryActionVariableResourceModel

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

	tflog.Info(ctx, "Update repository action variable", map[string]any{
		"user":  owner,
		"repo":  repo,
		"name":  data.Name.ValueString(),
		"value": data.Value.ValueString(),
	})

	// Generate API request body from plan
	opts := forgejo.CreateVariableOption{
		Name: data.Name.ValueString(),
		Data: data.Value.ValueString(),
	}

	// Validate API request body
	err := opts.Validate()
	if err != nil {
		resp.Diagnostics.AddError("Input validation error", err.Error())

		return
	}

	// Use Forgejo client to update repository action variable
	res, err := r.client.UpdateRepoActionVariable(
		owner,
		repo,
		data.Name.ValueString(),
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
		resp.Diagnostics.AddError("Unable to update repository action variable", msg)

		return
	}

	data.Repository = repositoryRefValue(data.Repository, rep)
	data.RepositoryID = types.Int64Value(rep.ID)

	// Save data into Terraform state
	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Delete deletes the resource and removes the Terraform state on success.
func (r *repositoryActionVariableResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	defer un(trace(ctx, "Delete repository action variable resource"))

	var data repositoryActionVariableResourceModel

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
		// The repository is gone, and the repository action variable with it
		return
	}
	owner, repo := rep.Owner.UserName, rep.Name

	tflog.Info(ctx, "Delete repository action variable", map[string]any{
		"user": owner,
		"repo": repo,
		"name": data.Name.ValueString(),
	})

	// Use Forgejo client to delete repository action variable
	res, err := r.client.DeleteRepoActionVariable(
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
					"Repository action variable with user '%s' repo '%s' and name %s not found: %s",
					owner,
					repo,
					data.Name.String(),
					err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to delete repository action variable", msg)

		return
	}
}

// ImportState is called when importing an existing resource.
// The import ID format is: owner:repo:variable_name
// Example: terraform import forgejo_repository_action_variable.example my-org:my-repo:MY_VARIABLE.
func (r *repositoryActionVariableResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	defer un(trace(ctx, "Import repository action variable resource"))

	parts := strings.Split(req.ID, ":")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		resp.Diagnostics.AddError(
			"Invalid import ID",
			fmt.Sprintf("Expected format: owner:repo:variable_name, got: %s", req.ID),
		)
		return
	}

	owner := parts[0]
	repo := parts[1]
	name := parts[2]

	tflog.Info(ctx, "Importing repository action variable", map[string]any{
		"owner": owner,
		"repo":  repo,
		"name":  name,
	})

	// Use Forgejo client to get repository by name
	rep, diags := plannedRepository(ctx, r.client, types.StringValue(fmt.Sprintf("%s/%s", owner, repo)), types.Int64Null())
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Use Forgejo client to get variable
	variable, res, err := r.client.GetRepoActionVariable(
		rep.Owner.UserName,
		rep.Name,
		name,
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
					"Repository action variable with user '%s' repo '%s' and name %s not found: %s",
					owner, repo, name, err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to import repository action variable", msg)

		return
	}

	var data repositoryActionVariableResourceModel
	data.Repository = types.StringValue(rep.FullName)
	data.RepositoryID = types.Int64Value(rep.ID)
	data.Name = types.StringValue(variable.Name)
	data.Value = types.StringValue(variable.Data)

	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// NewRepositoryActionVariableResource is a helper function to simplify the provider implementation.
func NewRepositoryActionVariableResource() resource.Resource {
	return &repositoryActionVariableResource{}
}
