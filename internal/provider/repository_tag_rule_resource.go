package provider

import (
	"context"
	"fmt"
	"strings"
	"time"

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
	_ resource.Resource                 = &repositoryTagRuleResource{}
	_ resource.ResourceWithConfigure    = &repositoryTagRuleResource{}
	_ resource.ResourceWithImportState  = &repositoryTagRuleResource{}
	_ resource.ResourceWithModifyPlan   = &repositoryTagRuleResource{}
	_ resource.ResourceWithUpgradeState = &repositoryTagRuleResource{}
)

// repositoryTagRuleResource is the resource implementation.
type repositoryTagRuleResource struct {
	client *forgejo.Client
}

// repositoryTagRuleResourceModel maps the resource schema data.
type repositoryTagRuleResourceModel struct {
	ID                  types.Int64  `tfsdk:"id"`
	Repository          types.String `tfsdk:"repository"`
	RepositoryID        types.Int64  `tfsdk:"repository_id"`
	Owner               types.String `tfsdk:"owner"`
	ProtectedTagPattern types.String `tfsdk:"protected_tag_pattern"`
	WhitelistUsernames  types.Set    `tfsdk:"whitelist_usernames"`
	WhitelistTeams      types.Set    `tfsdk:"whitelist_teams"`
	CreatedAt           types.String `tfsdk:"created_at"`
	UpdatedAt           types.String `tfsdk:"updated_at"`
}

// from converts the Forgejo TagProtection API response to the Terraform model.
func (m *repositoryTagRuleResourceModel) from(tp *forgejo.TagProtection, rep *forgejo.Repository) {
	m.ID = types.Int64Value(tp.ID)
	m.Repository = repositoryRefValue(m.Repository, rep)
	m.RepositoryID = types.Int64Value(rep.ID)
	m.Owner = types.StringValue(rep.Owner.UserName)
	m.ProtectedTagPattern = types.StringValue(tp.NamePattern)
	m.WhitelistUsernames = stringSliceToSet(tp.WhitelistUsernames)
	m.WhitelistTeams = stringSliceToSet(tp.WhitelistTeams)
	m.CreatedAt = types.StringValue(tp.Created.Format(time.RFC3339))
	m.UpdatedAt = types.StringValue(tp.Updated.Format(time.RFC3339))
}

// keepUnreportedAllowlist re-adds allowlist entries from prior (the plan or
// the previous state) that Forgejo omitted from tp. Forgejo only reports
// allowlisted users and teams that have read access to the repository. If
// lookup is nil, every omitted entry is kept, which is correct right after a
// successful write since Forgejo rejects unknown users and teams.
func (m *repositoryTagRuleResourceModel) keepUnreportedAllowlist(ctx context.Context, tp *forgejo.TagProtection, prior repositoryTagRuleResourceModel, lookup *allowlistReaderLookup) {
	var isUserReader, isTeamReader func(string) (bool, error)
	if lookup != nil {
		isUserReader = lookup.isUserReader
		isTeamReader = lookup.isTeamReader
	}
	m.WhitelistUsernames = mergeAllowlist(ctx, "whitelist_usernames", prior.WhitelistUsernames, tp.WhitelistUsernames, isUserReader)
	m.WhitelistTeams = mergeAllowlist(ctx, "whitelist_teams", prior.WhitelistTeams, tp.WhitelistTeams, isTeamReader)
}

// toCreateOption converts the Terraform model to Forgejo CreateTagProtectionOption.
func (m *repositoryTagRuleResourceModel) toCreateOption(ctx context.Context) (forgejo.CreateTagProtectionOption, error) {
	opt := forgejo.CreateTagProtectionOption{
		NamePattern: m.ProtectedTagPattern.ValueString(),
	}

	var err error

	opt.WhitelistUsernames, err = setToStringSlice(ctx, m.WhitelistUsernames)
	if err != nil {
		return opt, err
	}
	opt.WhitelistTeams, err = setToStringSlice(ctx, m.WhitelistTeams)
	if err != nil {
		return opt, err
	}

	return opt, nil
}

// toEditOption converts the Terraform model to Forgejo EditTagProtectionOption.
func (m *repositoryTagRuleResourceModel) toEditOption(ctx context.Context) (forgejo.EditTagProtectionOption, error) {
	opt := forgejo.EditTagProtectionOption{
		NamePattern: forgejo.OptionalString(m.ProtectedTagPattern.ValueString()),
	}

	var err error

	opt.WhitelistUsernames, err = setToStringSlice(ctx, m.WhitelistUsernames)
	if err != nil {
		return opt, err
	}
	opt.WhitelistTeams, err = setToStringSlice(ctx, m.WhitelistTeams)
	if err != nil {
		return opt, err
	}

	return opt, nil
}

// Metadata returns the resource type name.
func (r *repositoryTagRuleResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_repository_tag_rule"
}

// Schema defines the schema for the resource.
func (r *repositoryTagRuleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Forgejo repository tag rule resource. Manages tag protection rules for repositories.",
		Version:     1,

		Attributes: map[string]schema.Attribute{
			// Identification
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
			"protected_tag_pattern": schema.StringAttribute{
				Description: "Protected tag name pattern (e.g. `v*`, `release/**`).",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},

			// Computed (read-only)
			"id": schema.Int64Attribute{
				Description: "Numeric identifier of the tag protection rule.",
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"owner": schema.StringAttribute{
				Description: "Owner of the repository.",
				Computed:    true,
			},
			"created_at": schema.StringAttribute{
				Description: "Timestamp of when the tag rule was created.",
				Computed:    true,
			},
			"updated_at": schema.StringAttribute{
				Description: "Timestamp of when the tag rule was last updated.",
				Computed:    true,
			},

			// Optional
			"whitelist_usernames": schema.SetAttribute{
				Description: "Whitelisted users for creating matching tags. Forgejo only reports users with read access to the repository; others are kept in state as configured.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
			},
			"whitelist_teams": schema.SetAttribute{
				Description: "Whitelisted teams for creating matching tags. Forgejo only reports teams with access to the repository; others are kept in state as configured.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
			},
		},
	}
}

// Configure adds the provider configured client to the resource.
func (r *repositoryTagRuleResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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
func (r *repositoryTagRuleResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	modifyPlanRepositoryRef(ctx, r.client, req, resp)
}

// UpgradeState adds `repository_id` to state written before schema version 1.
func (r *repositoryTagRuleResource) UpgradeState(_ context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{
		0: upgradeParentRefState(fillRepositoryID(r.client)),
	}
}

// Create creates the resource and sets the initial Terraform state.
func (r *repositoryTagRuleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	defer un(trace(ctx, "Create repository tag rule resource"))

	var data repositoryTagRuleResourceModel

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

	tflog.Info(ctx, "Create repository tag rule", map[string]any{
		"owner":   owner,
		"repo":    repo,
		"pattern": data.ProtectedTagPattern.ValueString(),
	})

	opts, err := data.toCreateOption(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to build create options", err.Error())
		return
	}

	tp, res, err := r.client.CreateTagProtection(owner, repo, opts)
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
					"Repository tag rule for %s/%s forbidden: %s",
					owner, repo, err,
				)
			case 404:
				msg = fmt.Sprintf(
					"Repository %s/%s not found: %s",
					owner, repo, err,
				)
			case 422:
				msg = fmt.Sprintf("Input validation error: %s", err)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to create repository tag rule", msg)

		return
	}

	plan := data
	data.from(tp, rep)
	data.keepUnreportedAllowlist(ctx, tp, plan, nil)

	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Read refreshes the Terraform state with the latest data.
func (r *repositoryTagRuleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	defer un(trace(ctx, "Read repository tag rule resource"))

	var data repositoryTagRuleResourceModel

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
	if !found {
		// Forgejo v15 returns 404 instead of 403 for resources the token
		// can't see, so a missing repository is not proof that it is gone.
		resp.Diagnostics.AddError(
			"Unable to read repository tag rule",
			fmt.Sprintf(
				"Repository %s not found (or not visible to the configured token). Refusing to drop the tag rule from state.",
				data.Repository.ValueString(),
			),
		)
		return
	}
	owner, repo := rep.Owner.UserName, rep.Name

	tflog.Info(ctx, "Read repository tag rule", map[string]any{
		"owner":   owner,
		"repo":    repo,
		"id":      data.ID.ValueInt64(),
		"pattern": data.ProtectedTagPattern.ValueString(),
	})

	tp, res, err := r.client.GetTagProtection(owner, repo, data.ID.ValueInt64())
	if err != nil {
		var msg string
		if res == nil {
			msg = fmt.Sprintf("Unknown error with nil response: %s", err)
		} else {
			tflog.Error(ctx, "Error", map[string]any{
				"status": res.Status,
			})

			if res.StatusCode == 404 {
				// Forgejo v15 returns 404 instead of 403 for resources the token
				// can't see; only drop state if the repo is still visible (rule
				// genuinely gone), otherwise refuse to drop it (likely forbidden).
				if _, repoRes, _ := r.client.GetRepo(owner, repo); repoRes != nil && repoRes.StatusCode == 200 {
					resp.State.RemoveResource(ctx)
					return
				}
				resp.Diagnostics.AddError(
					"Unable to read repository tag rule",
					fmt.Sprintf(
						"Tag protection for repository %q returned 404, but the repository itself is not visible. "+
							"This may be a permission issue rather than a deletion; refusing to drop state automatically. "+
							"Verify access and re-import, or remove it from state if the repository was deleted.",
						data.Repository.ValueString(),
					),
				)
				return
			}

			msg = fmt.Sprintf("Unknown error: %s", err)
		}

		resp.Diagnostics.AddError(
			"Unable to read repository tag rule",
			msg,
		)

		return
	}

	prior := data
	data.from(tp, rep)
	data.keepUnreportedAllowlist(ctx, tp, prior, newAllowlistReaderLookup(r.client, owner, repo))

	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Update updates the resource and sets the updated Terraform state on success.
func (r *repositoryTagRuleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	defer un(trace(ctx, "Update repository tag rule resource"))

	var data repositoryTagRuleResourceModel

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

	tflog.Info(ctx, "Update repository tag rule", map[string]any{
		"owner":   owner,
		"repo":    repo,
		"id":      data.ID.ValueInt64(),
		"pattern": data.ProtectedTagPattern.ValueString(),
	})

	opts, err := data.toEditOption(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to build edit options", err.Error())
		return
	}

	tp, res, err := r.client.EditTagProtection(owner, repo, data.ID.ValueInt64(), opts)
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
					"Repository tag rule for %s/%s id %d forbidden: %s",
					owner, repo, data.ID.ValueInt64(), err,
				)
			case 404:
				msg = fmt.Sprintf(
					"Repository tag rule for %s/%s id %d not found: %s",
					owner, repo, data.ID.ValueInt64(), err,
				)
			case 422:
				msg = fmt.Sprintf("Input validation error: %s", err)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to update repository tag rule", msg)

		return
	}

	plan := data
	data.from(tp, rep)
	data.keepUnreportedAllowlist(ctx, tp, plan, nil)

	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Delete deletes the resource and removes the Terraform state on success.
func (r *repositoryTagRuleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	defer un(trace(ctx, "Delete repository tag rule resource"))

	var data repositoryTagRuleResourceModel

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
	if !found {
		// The repository is gone, and the tag rule with it
		return
	}
	owner, repo := rep.Owner.UserName, rep.Name

	tflog.Info(ctx, "Delete repository tag rule", map[string]any{
		"owner":   owner,
		"repo":    repo,
		"id":      data.ID.ValueInt64(),
		"pattern": data.ProtectedTagPattern.ValueString(),
	})

	res, err := r.client.DeleteTagProtection(owner, repo, data.ID.ValueInt64())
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
					"Repository tag rule for %s/%s id %d forbidden: %s",
					owner, repo, data.ID.ValueInt64(), err,
				)
			case 404:
				msg = fmt.Sprintf(
					"Repository tag rule for %s/%s id %d not found: %s",
					owner, repo, data.ID.ValueInt64(), err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to delete repository tag rule", msg)

		return
	}
}

// ImportState is called when importing an existing resource.
// The import ID format is: owner:repo:id
// Example: terraform import forgejo_repository_tag_rule.release my-org:my-repo:42.
func (r *repositoryTagRuleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	defer un(trace(ctx, "Import repository tag rule resource"))

	parts := strings.SplitN(req.ID, ":", 3)
	if len(parts) != 3 {
		resp.Diagnostics.AddError(
			"Invalid import ID",
			fmt.Sprintf("Expected format: owner:repo:id, got: %s", req.ID),
		)
		return
	}

	owner := parts[0]
	repo := parts[1]

	var id int64
	if _, err := fmt.Sscanf(parts[2], "%d", &id); err != nil {
		resp.Diagnostics.AddError(
			"Invalid import ID",
			fmt.Sprintf("Expected numeric id, got: %s", parts[2]),
		)
		return
	}

	tflog.Info(ctx, "Importing repository tag rule", map[string]any{
		"owner": owner,
		"repo":  repo,
		"id":    id,
	})

	tp, res, err := r.client.GetTagProtection(owner, repo, id)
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
					"Repository tag rule for %s/%s id %d not found: %s",
					owner, repo, id, err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to import repository tag rule", msg)

		return
	}

	rep, diags := plannedRepository(ctx, r.client, types.StringValue(fmt.Sprintf("%s/%s", owner, repo)), types.Int64Null())
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var data repositoryTagRuleResourceModel
	data.from(tp, rep)

	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// NewRepositoryTagRuleResource is a helper function to simplify the provider implementation.
func NewRepositoryTagRuleResource() resource.Resource {
	return &repositoryTagRuleResource{}
}
