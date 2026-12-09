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
	_ resource.Resource                 = &organizationActionSecretResource{}
	_ resource.ResourceWithConfigure    = &organizationActionSecretResource{}
	_ resource.ResourceWithModifyPlan   = &organizationActionSecretResource{}
	_ resource.ResourceWithUpgradeState = &organizationActionSecretResource{}
)

// organizationActionSecretResource is the resource implementation.
type organizationActionSecretResource struct {
	client *forgejo.Client
}

// organizationActionSecretResourceModel maps the resource schema data.
// https://pkg.go.dev/codeberg.org/mvdkleijn/forgejo-sdk/forgejo/v4#CreateSecretOption
type organizationActionSecretResourceModel struct {
	Organization   types.String `tfsdk:"organization"`
	OrganizationID types.Int64  `tfsdk:"organization_id"`
	Name           types.String `tfsdk:"name"`
	Data           types.String `tfsdk:"data"`
	CreatedAt      types.String `tfsdk:"created_at"`
}

// Metadata returns the resource type name.
func (r *organizationActionSecretResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_organization_action_secret"
}

// Schema defines the schema for the resource.
func (r *organizationActionSecretResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Forgejo organization action secret resource.",
		Version:     1,

		Attributes: map[string]schema.Attribute{
			"organization": schema.StringAttribute{
				Description: organizationRefDescription,
				Required:    true,
			},
			"organization_id": schema.Int64Attribute{
				Description: organizationIDDescription,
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
func (r *organizationActionSecretResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// ModifyPlan tells a renamed organization (update in place) from a different
// organization (replace) when `organization` changes.
func (r *organizationActionSecretResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	modifyPlanOrganizationRef(ctx, r.client, req, resp)
}

// UpgradeState adds `organization_id` to state written before schema version 1.
func (r *organizationActionSecretResource) UpgradeState(_ context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{
		0: upgradeParentRefState(fillOrganizationID(r.client)),
	}
}

// Create creates the resource and sets the initial Terraform state.
func (r *organizationActionSecretResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	defer un(trace(ctx, "Create organization action secret resource"))

	var data organizationActionSecretResourceModel

	// Read Terraform plan data into model
	diags := req.Plan.Get(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	org, diags := plannedOrganization(ctx, r.client, data.Organization, data.OrganizationID)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, "Create organization action secret", map[string]any{
		"org":  data.Organization.ValueString(),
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

	// Use Forgejo client to create new organization action secret
	res, err := r.client.CreateOrgActionSecret(
		data.Organization.ValueString(),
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
					"Organization with name %s not found: %s",
					data.Organization.String(),
					err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to create organization action secret", msg)

		return
	}

	// Use Forgejo client to get organization action secret
	secret, diags := r.getSecret(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}

	data.CreatedAt = types.StringValue(secret.Created.Format(time.RFC3339))
	data.OrganizationID = types.Int64Value(org.ID)

	// Save data into Terraform state
	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Read refreshes the Terraform state with the latest data.
func (r *organizationActionSecretResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	defer un(trace(ctx, "Read organization action secret resource"))

	var data organizationActionSecretResourceModel

	// Read Terraform prior state data into the model
	diags := req.State.Get(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Use Forgejo client to get organization action secret
	secret, diags := r.getSecret(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}

	data.CreatedAt = types.StringValue(secret.Created.Format(time.RFC3339))

	if data.OrganizationID.IsNull() {
		// State upgraded without a configured client
		org, res, err := r.client.GetOrg(data.Organization.ValueString())
		if err != nil {
			resp.Diagnostics.AddError(
				"Unable to read organization action secret",
				lookupErrorMessage("Organization", data.Organization.ValueString(), res, err),
			)

			return
		}

		data.OrganizationID = types.Int64Value(org.ID)
	}

	/*
	 * The secret exists, so we re-save the state from the prior state data.
	 * This is to signal to Terraform that the resource still exists without
	 * overriding the user's configuration casing for the name.
	 */
	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Update updates the resource and sets the updated Terraform state on success.
func (r *organizationActionSecretResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	defer un(trace(ctx, "Update organization action secret resource"))

	var data organizationActionSecretResourceModel

	// Read Terraform plan data into model
	diags := req.Plan.Get(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// A changed organization name has to be the name of the same organization
	org, diags := plannedOrganization(ctx, r.client, data.Organization, data.OrganizationID)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, "Update organization action secret", map[string]any{
		"org":  data.Organization.ValueString(),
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

	// Use Forgejo client to update organization action secret
	res, err := r.client.CreateOrgActionSecret(
		data.Organization.ValueString(),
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
					"Organization with name %s not found: %s",
					data.Organization.String(),
					err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to update organization action secret", msg)

		return
	}

	data.OrganizationID = types.Int64Value(org.ID)

	// Save data into Terraform state
	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Delete deletes the resource and removes the Terraform state on success.
func (r *organizationActionSecretResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	defer un(trace(ctx, "Delete organization action secret resource"))

	var data organizationActionSecretResourceModel

	// Read Terraform prior state data into the model
	diags := req.State.Get(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, "Delete organization action secret", map[string]any{
		"org":  data.Organization.ValueString(),
		"name": data.Name.ValueString(),
	})

	// Use Forgejo client to delete organization action secret
	res, err := r.client.DeleteOrgActionSecret(
		data.Organization.ValueString(),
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
					"Organization action secret with org %s and name %s not found: %s",
					data.Organization.String(),
					data.Name.String(),
					err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to delete organization action secret", msg)

		return
	}
}

func (r *organizationActionSecretResource) getSecret(ctx context.Context, data *organizationActionSecretResourceModel) (*forgejo.Secret, diag.Diagnostics) {
	tflog.Info(ctx, "List organization action secrets", map[string]any{
		"org":  data.Organization.ValueString(),
		"name": data.Name.ValueString(),
	})

	// Use Forgejo client to list organization action secrets
	secrets, res, err := r.client.ListOrgActionSecret(
		data.Organization.ValueString(),
		forgejo.ListOrgActionSecretOption{},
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
					"Organization action secrets with org %s not found: %s",
					data.Organization.String(),
					err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		diags.AddError("Unable to list organization action secrets", msg)

		return nil, diags
	}

	// Search for organization action secrets with given name
	idx := slices.IndexFunc(secrets, func(s *forgejo.Secret) bool {
		return strings.EqualFold(s.Name, data.Name.ValueString())
	})
	if idx == -1 {
		var diags diag.Diagnostics
		diags.AddError(
			"Unable to find organization action secret by name",
			fmt.Sprintf(
				"Organization action secret with org %s and name %s not found.",
				data.Organization.String(),
				data.Name.String(),
			),
		)

		return nil, diags
	}

	return secrets[idx], nil
}

// NewOrganizationActionSecretResource is a helper function to simplify the provider implementation.
func NewOrganizationActionSecretResource() resource.Resource {
	return &organizationActionSecretResource{}
}
