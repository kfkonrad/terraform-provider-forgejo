package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"codeberg.org/mvdkleijn/forgejo-sdk/forgejo/v4"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ resource.Resource                = &organizationResource{}
	_ resource.ResourceWithConfigure   = &organizationResource{}
	_ resource.ResourceWithImportState = &organizationResource{}
)

// organizationResource is the resource implementation.
type organizationResource struct {
	client *forgejo.Client
}

// organizationResourceModel maps the resource schema data.
// https://pkg.go.dev/codeberg.org/mvdkleijn/forgejo-sdk/forgejo/v4#Organization
type organizationResourceModel struct {
	ID                        types.Int64  `tfsdk:"id"`
	Name                      types.String `tfsdk:"name"`
	FullName                  types.String `tfsdk:"full_name"`
	AvatarURL                 types.String `tfsdk:"avatar_url"`
	Description               types.String `tfsdk:"description"`
	Website                   types.String `tfsdk:"website"`
	Location                  types.String `tfsdk:"location"`
	Visibility                types.String `tfsdk:"visibility"`
	RepoAdminChangeTeamAccess types.Bool   `tfsdk:"repo_admin_change_team_access"`
}

func (m *organizationResourceModel) from(o *forgejo.Organization) {
	m.ID = types.Int64Value(o.ID)
	m.Name = types.StringValue(o.UserName)
	m.FullName = types.StringValue(o.FullName)
	m.AvatarURL = types.StringValue(o.AvatarURL)
	m.Description = types.StringValue(o.Description)
	m.Website = types.StringValue(o.Website)
	m.Location = types.StringValue(o.Location)
	m.Visibility = types.StringValue(o.Visibility)
}
func (m *organizationResourceModel) to(o *forgejo.EditOrgOption) {
	if o == nil {
		o = new(forgejo.EditOrgOption)
	}

	o.FullName = m.FullName.ValueString()
	o.Description = m.Description.ValueString()
	o.Website = m.Website.ValueString()
	o.Location = m.Location.ValueString()
	o.Visibility = forgejo.VisibleType(m.Visibility.ValueString())
}

// Metadata returns the resource type name.
func (r *organizationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_organization"
}

// Schema defines the schema for the resource.
func (r *organizationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Forgejo organization resource.",

		Attributes: map[string]schema.Attribute{
			"id": schema.Int64Attribute{
				Description: "Numeric identifier of the organization.",
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "Name of the organization. Changing this renames the organization in place (requires Forgejo 11.0 or later).",
				Required:    true,
			},
			"full_name": schema.StringAttribute{
				Description: "Full name of the organization.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"avatar_url": schema.StringAttribute{
				Description: "Avatar URL of the organization.",
				Computed:    true,
			},
			"description": schema.StringAttribute{
				Description: "Description of the organization.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"website": schema.StringAttribute{
				Description: "Website of the organization.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"location": schema.StringAttribute{
				Description: "Location of the organization.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"visibility": schema.StringAttribute{
				Description: "Visibility of the organization. Allowed values: `public` (default), `limited`, `private`.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf(
						"public",
						"limited",
						"private",
					),
				},
			},
			"repo_admin_change_team_access": schema.BoolAttribute{
				Description: "Whether repository admin can add and remove access for teams. Defaults to `true`.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
			},
		},
	}
}

// Configure adds the provider configured client to the resource.
func (r *organizationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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
// The import ID format is: org_name
// Example: terraform import forgejo_organization.my_org my-org.
func (r *organizationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	defer un(trace(ctx, "Import organization resource"))

	orgName := req.ID

	tflog.Info(ctx, "Importing organization", map[string]any{
		"name": orgName,
	})

	// Fetch the organization from Forgejo API
	org, res, err := r.client.GetOrg(orgName)
	if err != nil {
		if res != nil {
			tflog.Error(ctx, "Error fetching organization", map[string]any{
				"status": res.Status,
			})
		}

		var msg string
		if res != nil {
			switch res.StatusCode {
			case 404:
				msg = fmt.Sprintf("Organization with name %s not found", orgName)
			default:
				msg = fmt.Sprintf("Error fetching organization: %s", err)
			}
		} else {
			msg = fmt.Sprintf("Error fetching organization: %s", err)
		}
		resp.Diagnostics.AddError("Unable to import organization", msg)
		return
	}

	// Initialize state model with fetched data
	var data organizationResourceModel
	data.from(org)

	// Note: repo_admin_change_team_access is not returned by the API,
	// so we'll set it to the default value
	data.RepoAdminChangeTeamAccess = types.BoolValue(true)

	// Save the imported state
	diags := resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, "Organization imported successfully", map[string]any{
		"id":   org.ID,
		"name": org.UserName,
	})
}

// Create creates the resource and sets the initial Terraform state.
func (r *organizationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	defer un(trace(ctx, "Create organization resource"))

	var data organizationResourceModel

	// Read Terraform plan data into model
	diags := req.Plan.Get(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, "Create organization", map[string]any{
		"name":                          data.Name.ValueString(),
		"full_name":                     data.FullName.ValueString(),
		"description":                   data.Description.ValueString(),
		"website":                       data.Website.ValueString(),
		"location":                      data.Location.ValueString(),
		"visibility":                    data.Visibility.ValueString(),
		"repo_admin_change_team_access": data.RepoAdminChangeTeamAccess.ValueBool(),
	})

	// Generate API request body from plan
	opts := forgejo.CreateOrgOption{
		Name:                      data.Name.ValueString(),
		FullName:                  data.FullName.ValueString(),
		Description:               data.Description.ValueString(),
		Website:                   data.Website.ValueString(),
		Location:                  data.Location.ValueString(),
		Visibility:                forgejo.VisibleType(data.Visibility.ValueString()),
		RepoAdminChangeTeamAccess: data.RepoAdminChangeTeamAccess.ValueBool(),
	}

	// Validate API request body
	err := opts.Validate()
	if err != nil {
		resp.Diagnostics.AddError("Input validation error", err.Error())

		return
	}

	// Use Forgejo client to create new organization
	org, res, err := r.client.CreateOrg(opts)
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
					"Organization with name %s forbidden: %s",
					data.Name.String(),
					err,
				)
			case 422:
				msg = fmt.Sprintf("Input validation error: %s", err)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to create organization", msg)

		return
	}

	// Map response body to model
	data.from(org)

	// Save data into Terraform state
	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Read refreshes the Terraform state with the latest data.
func (r *organizationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	defer un(trace(ctx, "Read organization resource"))

	var data organizationResourceModel

	// Read Terraform prior state data into the model
	diags := req.State.Get(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, "Read organization", map[string]any{
		"name": data.Name.ValueString(),
	})

	// Use Forgejo client to get organization by name
	org, res, err := r.client.GetOrg(data.Name.ValueString())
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
					"Organization with name %s not found: %s",
					data.Name.String(),
					err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to read organization", msg)

		return
	}

	// Map response body to model
	data.from(org)

	// Save data into Terraform state
	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Update updates the resource and sets the updated Terraform state on success.
func (r *organizationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	defer un(trace(ctx, "Update organization resource"))

	var (
		data  organizationResourceModel
		state organizationResourceModel
	)

	// Read Terraform plan data into model
	diags := req.Plan.Get(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Read Terraform prior state data into the model
	diags = req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Rename the organization first; all later calls address it by its new name
	if !data.Name.Equal(state.Name) {
		tflog.Info(ctx, "Rename organization", map[string]any{
			"old_name": state.Name.ValueString(),
			"new_name": data.Name.ValueString(),
		})

		res, err := r.client.RenameOrg(
			state.Name.ValueString(),
			forgejo.RenameOrgOption{NewName: data.Name.ValueString()},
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
						"Organization with name %s forbidden: %s",
						state.Name.String(),
						err,
					)
				case 404:
					msg = fmt.Sprintf(
						"Organization with name %s not found (renaming organizations requires Forgejo 11.0 or later): %s",
						state.Name.String(),
						err,
					)
				case 422:
					msg = fmt.Sprintf("Input validation error: %s", err)
				default:
					msg = fmt.Sprintf("Unknown error: %s", err)
				}
			}
			resp.Diagnostics.AddError("Unable to rename organization", msg)

			return
		}
	}

	tflog.Info(ctx, "Update organization", map[string]any{
		"name":        data.Name.ValueString(),
		"full_name":   data.FullName.ValueString(),
		"description": data.Description.ValueString(),
		"website":     data.Website.ValueString(),
		"location":    data.Location.ValueString(),
		"visibility":  data.Visibility.ValueString(),
	})

	// Generate API request body from plan
	opts := forgejo.EditOrgOption{}
	data.to(&opts)

	// Validate API request body
	err := opts.Validate()
	if err != nil {
		resp.Diagnostics.AddError("Input validation error", err.Error())

		return
	}

	// Use Forgejo client to update existing organization
	res, err := r.client.EditOrg(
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
			case 404:
				msg = fmt.Sprintf(
					"Organization with name %s not found: %s",
					data.Name.String(),
					err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to update organization", msg)

		return
	}

	// Use Forgejo client to fetch updated organization
	org, res, err := r.client.GetOrg(data.Name.ValueString())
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
					"Organization with name %s not found: %s",
					data.Name.String(),
					err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to read organization", msg)

		return
	}

	// Map response body to model
	data.from(org)

	// Save data into Terraform state
	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Delete deletes the resource and removes the Terraform state on success.
func (r *organizationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	defer un(trace(ctx, "Delete organization resource"))

	var data organizationResourceModel

	// Read Terraform prior state data into the model
	diags := req.State.Get(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, "Delete organization", map[string]any{
		"name": data.Name.ValueString(),
	})

	// Use Forgejo client to delete existing organization
	res, err := r.client.DeleteOrg(data.Name.ValueString())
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
					"Organization with name %s not found: %s",
					data.Name.String(),
					err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to delete organization", msg)

		return
	}
}

// NewOrganizationResource is a helper function to simplify the provider implementation.
func NewOrganizationResource() resource.Resource {
	return &organizationResource{}
}
