package provider

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"codeberg.org/mvdkleijn/forgejo-sdk/forgejo/v4"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ resource.Resource                 = &repositoryBranchRuleResource{}
	_ resource.ResourceWithConfigure    = &repositoryBranchRuleResource{}
	_ resource.ResourceWithImportState  = &repositoryBranchRuleResource{}
	_ resource.ResourceWithModifyPlan   = &repositoryBranchRuleResource{}
	_ resource.ResourceWithUpgradeState = &repositoryBranchRuleResource{}
)

// repositoryBranchRuleResource is the resource implementation.
type repositoryBranchRuleResource struct {
	client *forgejo.Client
}

// repositoryBranchRuleResourceModel maps the resource schema data.
type repositoryBranchRuleResourceModel struct {
	Repository                    types.String `tfsdk:"repository"`
	RepositoryID                  types.Int64  `tfsdk:"repository_id"`
	Owner                         types.String `tfsdk:"owner"`
	ProtectedBranchPattern        types.String `tfsdk:"protected_branch_pattern"`
	BranchName                    types.String `tfsdk:"branch_name"`
	EnablePush                    types.Bool   `tfsdk:"enable_push"`
	EnablePushWhitelist           types.Bool   `tfsdk:"enable_push_whitelist"`
	PushWhitelistUsernames        types.Set    `tfsdk:"push_whitelist_usernames"`
	PushWhitelistTeams            types.Set    `tfsdk:"push_whitelist_teams"`
	PushWhitelistDeployKeys       types.Bool   `tfsdk:"push_whitelist_deploy_keys"`
	RequireSignedCommits          types.Bool   `tfsdk:"require_signed_commits"`
	RequiredApprovals             types.Int64  `tfsdk:"required_approvals"`
	EnableApprovalsWhitelist      types.Bool   `tfsdk:"enable_approvals_whitelist"`
	ApprovalsWhitelistUsernames   types.Set    `tfsdk:"approvals_whitelist_usernames"`
	ApprovalsWhitelistTeams       types.Set    `tfsdk:"approvals_whitelist_teams"`
	DismissStaleApprovals         types.Bool   `tfsdk:"dismiss_stale_approvals"`
	EnableStatusCheck             types.Bool   `tfsdk:"enable_status_check"`
	StatusCheckContexts           types.Set    `tfsdk:"status_check_contexts"`
	EnableMergeWhitelist          types.Bool   `tfsdk:"enable_merge_whitelist"`
	MergeWhitelistUsernames       types.Set    `tfsdk:"merge_whitelist_usernames"`
	MergeWhitelistTeams           types.Set    `tfsdk:"merge_whitelist_teams"`
	BlockOnRejectedReviews        types.Bool   `tfsdk:"block_on_rejected_reviews"`
	BlockOnOfficialReviewRequests types.Bool   `tfsdk:"block_on_official_review_requests"`
	BlockOnOutdatedBranch         types.Bool   `tfsdk:"block_on_outdated_branch"`
	ProtectedFilePatterns         types.String `tfsdk:"protected_file_patterns"`
	UnprotectedFilePatterns       types.String `tfsdk:"unprotected_file_patterns"`
	CreatedAt                     types.String `tfsdk:"created_at"`
	UpdatedAt                     types.String `tfsdk:"updated_at"`
}

// from converts the Forgejo BranchProtection API response to the Terraform model.
func (m *repositoryBranchRuleResourceModel) from(bp *forgejo.BranchProtection, rep *forgejo.Repository) {
	m.Repository = repositoryRefValue(m.Repository, rep)
	m.RepositoryID = types.Int64Value(rep.ID)
	m.Owner = types.StringValue(rep.Owner.UserName)
	m.ProtectedBranchPattern = types.StringValue(bp.RuleName)
	m.BranchName = types.StringValue(bp.BranchName)
	m.EnablePush = types.BoolValue(bp.EnablePush)
	m.EnablePushWhitelist = types.BoolValue(bp.EnablePushWhitelist)
	m.PushWhitelistUsernames = stringSliceToSet(bp.PushWhitelistUsernames)
	m.PushWhitelistTeams = stringSliceToSet(bp.PushWhitelistTeams)
	m.PushWhitelistDeployKeys = types.BoolValue(bp.PushWhitelistDeployKeys)
	m.RequireSignedCommits = types.BoolValue(bp.RequireSignedCommits)
	m.RequiredApprovals = types.Int64Value(bp.RequiredApprovals)
	m.EnableApprovalsWhitelist = types.BoolValue(bp.EnableApprovalsWhitelist)
	m.ApprovalsWhitelistUsernames = stringSliceToSet(bp.ApprovalsWhitelistUsernames)
	m.ApprovalsWhitelistTeams = stringSliceToSet(bp.ApprovalsWhitelistTeams)
	m.DismissStaleApprovals = types.BoolValue(bp.DismissStaleApprovals)
	m.EnableStatusCheck = types.BoolValue(bp.EnableStatusCheck)
	m.StatusCheckContexts = stringSliceToSet(bp.StatusCheckContexts)
	m.EnableMergeWhitelist = types.BoolValue(bp.EnableMergeWhitelist)
	m.MergeWhitelistUsernames = stringSliceToSet(bp.MergeWhitelistUsernames)
	m.MergeWhitelistTeams = stringSliceToSet(bp.MergeWhitelistTeams)
	m.BlockOnRejectedReviews = types.BoolValue(bp.BlockOnRejectedReviews)
	m.BlockOnOfficialReviewRequests = types.BoolValue(bp.BlockOnOfficialReviewRequests)
	m.BlockOnOutdatedBranch = types.BoolValue(bp.BlockOnOutdatedBranch)
	m.ProtectedFilePatterns = types.StringValue(bp.ProtectedFilePatterns)
	m.UnprotectedFilePatterns = types.StringValue(bp.UnprotectedFilePatterns)
	m.CreatedAt = types.StringValue(bp.Created.Format(time.RFC3339))
	m.UpdatedAt = types.StringValue(bp.Updated.Format(time.RFC3339))
}

// checkDroppedAllowlists reports an error for every planned allowlist entry
// that Forgejo did not save. Unlike tag protections, Forgejo silently drops
// branch protection allowlist entries that lack the required repository
// access when saving, so they are neither stored nor enforced.
func (m *repositoryBranchRuleResourceModel) checkDroppedAllowlists(ctx context.Context, bp *forgejo.BranchProtection, diags *diag.Diagnostics) {
	const (
		userWrite = "users need write access to the repository"
		userRead  = "users need read access to the repository (as a collaborator, team member or owner)"
		team      = "teams need access to the repository, and the repository must belong to an organization"
	)

	checks := []struct {
		attr     string
		planned  types.Set
		reported []string
		reason   string
	}{
		{"push_whitelist_usernames", m.PushWhitelistUsernames, bp.PushWhitelistUsernames, userWrite},
		{"push_whitelist_teams", m.PushWhitelistTeams, bp.PushWhitelistTeams, team},
		{"merge_whitelist_usernames", m.MergeWhitelistUsernames, bp.MergeWhitelistUsernames, userWrite},
		{"merge_whitelist_teams", m.MergeWhitelistTeams, bp.MergeWhitelistTeams, team},
		{"approvals_whitelist_usernames", m.ApprovalsWhitelistUsernames, bp.ApprovalsWhitelistUsernames, userRead},
		{"approvals_whitelist_teams", m.ApprovalsWhitelistTeams, bp.ApprovalsWhitelistTeams, team},
	}

	for _, c := range checks {
		dropped := droppedAllowlistEntries(ctx, c.planned, c.reported)
		if len(dropped) == 0 {
			continue
		}
		diags.AddAttributeError(
			path.Root(c.attr),
			"Forgejo dropped allowlist entries",
			fmt.Sprintf(
				"Forgejo did not save %s in %q for repository %q because they lack the required access: %s. "+
					"Grant the access first, or remove the entries from the configuration.",
				quoteJoin(dropped), c.attr, m.Repository.ValueString(), c.reason,
			),
		)
	}
}

// quoteJoin quotes and comma-separates values for error messages.
func quoteJoin(vals []string) string {
	quoted := make([]string, len(vals))
	for i, v := range vals {
		quoted[i] = fmt.Sprintf("%q", v)
	}
	return strings.Join(quoted, ", ")
}

// toCreateOption converts the Terraform model to Forgejo CreateBranchProtectionOption.
func (m *repositoryBranchRuleResourceModel) toCreateOption(ctx context.Context) (forgejo.CreateBranchProtectionOption, error) {
	opt := forgejo.CreateBranchProtectionOption{
		RuleName:                      m.ProtectedBranchPattern.ValueString(),
		EnablePush:                    m.EnablePush.ValueBool(),
		EnablePushWhitelist:           m.EnablePushWhitelist.ValueBool(),
		PushWhitelistDeployKeys:       m.PushWhitelistDeployKeys.ValueBool(),
		RequireSignedCommits:          m.RequireSignedCommits.ValueBool(),
		RequiredApprovals:             m.RequiredApprovals.ValueInt64(),
		EnableApprovalsWhitelist:      m.EnableApprovalsWhitelist.ValueBool(),
		DismissStaleApprovals:         m.DismissStaleApprovals.ValueBool(),
		EnableStatusCheck:             m.EnableStatusCheck.ValueBool(),
		EnableMergeWhitelist:          m.EnableMergeWhitelist.ValueBool(),
		BlockOnRejectedReviews:        m.BlockOnRejectedReviews.ValueBool(),
		BlockOnOfficialReviewRequests: m.BlockOnOfficialReviewRequests.ValueBool(),
		BlockOnOutdatedBranch:         m.BlockOnOutdatedBranch.ValueBool(),
		ProtectedFilePatterns:         m.ProtectedFilePatterns.ValueString(),
		UnprotectedFilePatterns:       m.UnprotectedFilePatterns.ValueString(),
	}

	var err error

	opt.PushWhitelistUsernames, err = setToStringSlice(ctx, m.PushWhitelistUsernames)
	if err != nil {
		return opt, err
	}
	opt.PushWhitelistTeams, err = setToStringSlice(ctx, m.PushWhitelistTeams)
	if err != nil {
		return opt, err
	}
	opt.ApprovalsWhitelistUsernames, err = setToStringSlice(ctx, m.ApprovalsWhitelistUsernames)
	if err != nil {
		return opt, err
	}
	opt.ApprovalsWhitelistTeams, err = setToStringSlice(ctx, m.ApprovalsWhitelistTeams)
	if err != nil {
		return opt, err
	}
	opt.StatusCheckContexts, err = setToStringSlice(ctx, m.StatusCheckContexts)
	if err != nil {
		return opt, err
	}
	opt.MergeWhitelistUsernames, err = setToStringSlice(ctx, m.MergeWhitelistUsernames)
	if err != nil {
		return opt, err
	}
	opt.MergeWhitelistTeams, err = setToStringSlice(ctx, m.MergeWhitelistTeams)
	if err != nil {
		return opt, err
	}

	return opt, nil
}

// toEditOption converts the Terraform model to Forgejo EditBranchProtectionOption.
func (m *repositoryBranchRuleResourceModel) toEditOption(ctx context.Context) (forgejo.EditBranchProtectionOption, error) {
	opt := forgejo.EditBranchProtectionOption{
		EnablePush:                    forgejo.OptionalBool(m.EnablePush.ValueBool()),
		EnablePushWhitelist:           forgejo.OptionalBool(m.EnablePushWhitelist.ValueBool()),
		PushWhitelistDeployKeys:       forgejo.OptionalBool(m.PushWhitelistDeployKeys.ValueBool()),
		RequireSignedCommits:          forgejo.OptionalBool(m.RequireSignedCommits.ValueBool()),
		RequiredApprovals:             forgejo.OptionalInt64(m.RequiredApprovals.ValueInt64()),
		EnableApprovalsWhitelist:      forgejo.OptionalBool(m.EnableApprovalsWhitelist.ValueBool()),
		DismissStaleApprovals:         forgejo.OptionalBool(m.DismissStaleApprovals.ValueBool()),
		EnableStatusCheck:             forgejo.OptionalBool(m.EnableStatusCheck.ValueBool()),
		EnableMergeWhitelist:          forgejo.OptionalBool(m.EnableMergeWhitelist.ValueBool()),
		BlockOnRejectedReviews:        forgejo.OptionalBool(m.BlockOnRejectedReviews.ValueBool()),
		BlockOnOfficialReviewRequests: forgejo.OptionalBool(m.BlockOnOfficialReviewRequests.ValueBool()),
		BlockOnOutdatedBranch:         forgejo.OptionalBool(m.BlockOnOutdatedBranch.ValueBool()),
		ProtectedFilePatterns:         forgejo.OptionalString(m.ProtectedFilePatterns.ValueString()),
		UnprotectedFilePatterns:       forgejo.OptionalString(m.UnprotectedFilePatterns.ValueString()),
	}

	var err error

	opt.PushWhitelistUsernames, err = setToStringSlice(ctx, m.PushWhitelistUsernames)
	if err != nil {
		return opt, err
	}
	opt.PushWhitelistTeams, err = setToStringSlice(ctx, m.PushWhitelistTeams)
	if err != nil {
		return opt, err
	}
	opt.ApprovalsWhitelistUsernames, err = setToStringSlice(ctx, m.ApprovalsWhitelistUsernames)
	if err != nil {
		return opt, err
	}
	opt.ApprovalsWhitelistTeams, err = setToStringSlice(ctx, m.ApprovalsWhitelistTeams)
	if err != nil {
		return opt, err
	}
	opt.StatusCheckContexts, err = setToStringSlice(ctx, m.StatusCheckContexts)
	if err != nil {
		return opt, err
	}
	opt.MergeWhitelistUsernames, err = setToStringSlice(ctx, m.MergeWhitelistUsernames)
	if err != nil {
		return opt, err
	}
	opt.MergeWhitelistTeams, err = setToStringSlice(ctx, m.MergeWhitelistTeams)
	if err != nil {
		return opt, err
	}

	return opt, nil
}

// stringSliceToSet converts a Go []string to a Terraform types.Set.
func stringSliceToSet(s []string) types.Set {
	if len(s) > 0 {
		vals := make([]attr.Value, len(s))
		for i, v := range s {
			vals[i] = types.StringValue(v)
		}
		return types.SetValueMust(types.StringType, vals)
	}
	return types.SetNull(types.StringType)
}

// setToStringSlice converts a Terraform types.Set to a Go []string.
func setToStringSlice(ctx context.Context, s types.Set) ([]string, error) {
	if s.IsNull() || s.IsUnknown() {
		return nil, nil
	}
	var result []string
	diags := s.ElementsAs(ctx, &result, false)
	if diags.HasError() {
		return nil, fmt.Errorf("failed to convert set to string slice: %s", diags.Errors()[0].Detail())
	}
	return result, nil
}

// Metadata returns the resource type name.
func (r *repositoryBranchRuleResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_repository_branch_rule"
}

// Schema defines the schema for the resource.
func (r *repositoryBranchRuleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Forgejo repository branch rule resource. Manages branch protection rules for repositories.",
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
			"protected_branch_pattern": schema.StringAttribute{
				Description: "Protected branch name pattern (e.g. `main`, `release/**`).",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},

			// Computed (read-only)
			"owner": schema.StringAttribute{
				Description: "Owner of the repository.",
				Computed:    true,
			},
			"branch_name": schema.StringAttribute{
				Description: "The branch name matched by this rule.",
				Computed:    true,
			},
			"created_at": schema.StringAttribute{
				Description: "Timestamp of when the branch rule was created.",
				Computed:    true,
			},
			"updated_at": schema.StringAttribute{
				Description: "Timestamp of when the branch rule was last updated.",
				Computed:    true,
			},

			// Push section
			"enable_push": schema.BoolAttribute{
				Description: "Enable push to the protected branch. Defaults to `false`.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"enable_push_whitelist": schema.BoolAttribute{
				Description: "Whitelist restricted push. Requires `enable_push` to be `true`. Defaults to `false`.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"push_whitelist_usernames": schema.SetAttribute{
				Description: "Whitelisted users for pushing. Users need write access to the repository; Forgejo silently drops others, which the provider reports as an error.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
			},
			"push_whitelist_teams": schema.SetAttribute{
				Description: "Whitelisted teams for pushing. Teams need access to the repository; Forgejo silently drops others, which the provider reports as an error.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
			},
			"push_whitelist_deploy_keys": schema.BoolAttribute{
				Description: "Whitelist deploy keys with write access to push. Requires `enable_push` and `enable_push_whitelist` to be `true`. Defaults to `false`.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"require_signed_commits": schema.BoolAttribute{
				Description: "Require signed commits. Defaults to `false`.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},

			// Pull request approvals section
			"required_approvals": schema.Int64Attribute{
				Description: "Number of required approvals. Defaults to `0`.",
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(0),
			},
			"enable_approvals_whitelist": schema.BoolAttribute{
				Description: "Restrict approvals to whitelisted users or teams. Defaults to `false`.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"approvals_whitelist_usernames": schema.SetAttribute{
				Description: "Whitelisted reviewers. Users need read access to the repository; Forgejo silently drops others, which the provider reports as an error.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
			},
			"approvals_whitelist_teams": schema.SetAttribute{
				Description: "Whitelisted teams for reviews. Teams need access to the repository; Forgejo silently drops others, which the provider reports as an error.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
			},
			"dismiss_stale_approvals": schema.BoolAttribute{
				Description: "Dismiss stale approvals when new commits are pushed. Defaults to `false`.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},

			// Status checks section
			"enable_status_check": schema.BoolAttribute{
				Description: "Enable status check. Defaults to `false`.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"status_check_contexts": schema.SetAttribute{
				Description: "Status check patterns.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
			},

			// Pull request merge section
			"enable_merge_whitelist": schema.BoolAttribute{
				Description: "Enable merge whitelist. Defaults to `false`.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"merge_whitelist_usernames": schema.SetAttribute{
				Description: "Whitelisted users for merging. Users need write access to the repository; Forgejo silently drops others, which the provider reports as an error.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
			},
			"merge_whitelist_teams": schema.SetAttribute{
				Description: "Whitelisted teams for merging. Teams need access to the repository; Forgejo silently drops others, which the provider reports as an error.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
			},
			"block_on_rejected_reviews": schema.BoolAttribute{
				Description: "Block merge on rejected reviews. Defaults to `false`.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"block_on_official_review_requests": schema.BoolAttribute{
				Description: "Block merge on official review requests. Defaults to `false`.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"block_on_outdated_branch": schema.BoolAttribute{
				Description: "Block merge if pull request is outdated. Defaults to `false`.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},

			// File patterns section
			"protected_file_patterns": schema.StringAttribute{
				Description: "Protected file patterns (semicolon-separated glob patterns). Defaults to `\"\"`.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"unprotected_file_patterns": schema.StringAttribute{
				Description: "Unprotected file patterns (semicolon-separated glob patterns). Defaults to `\"\"`.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
		},
	}
}

// ModifyPlan rejects attribute combinations that Forgejo silently normalizes
// server-side. Forgejo persists the push whitelist as
// `enable_push && enable_push_whitelist` and the deploy key whitelist as
// `enable_push && enable_push_whitelist && push_whitelist_deploy_keys`. Sending
// them without `enable_push` makes the API return values that differ from the
// plan, which Terraform reports as "Provider produced inconsistent result after
// apply".
//
// It also tells a renamed repository (update in place) from a different
// repository (replace) when `repository` changes.
func (r *repositoryBranchRuleResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	modifyPlanRepositoryRef(ctx, r.client, req, resp)
	if resp.Diagnostics.HasError() {
		return
	}

	// The plan is null when the resource is being destroyed.
	if req.Plan.Raw.IsNull() {
		return
	}

	var plan repositoryBranchRuleResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if plan.EnablePush.IsUnknown() || plan.EnablePushWhitelist.IsUnknown() {
		return
	}

	if plan.EnablePushWhitelist.ValueBool() && !plan.EnablePush.ValueBool() {
		resp.Diagnostics.AddAttributeError(
			path.Root("enable_push_whitelist"),
			"Invalid Attribute Combination",
			"Attribute \"enable_push_whitelist\" can only be enabled when \"enable_push\" is enabled.",
		)

		return
	}

	if plan.PushWhitelistDeployKeys.IsUnknown() {
		return
	}

	if plan.PushWhitelistDeployKeys.ValueBool() && !plan.EnablePushWhitelist.ValueBool() {
		resp.Diagnostics.AddAttributeError(
			path.Root("push_whitelist_deploy_keys"),
			"Invalid Attribute Combination",
			"Attribute \"push_whitelist_deploy_keys\" can only be enabled when both \"enable_push\" and "+
				"\"enable_push_whitelist\" are enabled.",
		)
	}
}

// Configure adds the provider configured client to the resource.
func (r *repositoryBranchRuleResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// UpgradeState adds `repository_id` to state written before schema version 1.
func (r *repositoryBranchRuleResource) UpgradeState(_ context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{
		0: upgradeParentRefState(fillRepositoryID(r.client)),
	}
}

// Create creates the resource and sets the initial Terraform state.
func (r *repositoryBranchRuleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	defer un(trace(ctx, "Create repository branch rule resource"))

	var data repositoryBranchRuleResourceModel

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

	tflog.Info(ctx, "Create repository branch rule", map[string]any{
		"owner":   owner,
		"repo":    repo,
		"pattern": data.ProtectedBranchPattern.ValueString(),
	})

	opts, err := data.toCreateOption(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to build create options", err.Error())
		return
	}

	bp, res, err := r.client.CreateBranchProtection(owner, repo, opts)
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
					"Repository branch rule for %s/%s forbidden: %s",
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
		resp.Diagnostics.AddError("Unable to create repository branch rule", msg)

		return
	}

	// Check against the plan before overwriting it with the API response.
	// Returning an error makes Terraform skip its consistency check, while
	// the state below still records what Forgejo actually saved.
	data.checkDroppedAllowlists(ctx, bp, &resp.Diagnostics)
	data.from(bp, rep)

	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Read refreshes the Terraform state with the latest data.
func (r *repositoryBranchRuleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	defer un(trace(ctx, "Read repository branch rule resource"))

	var data repositoryBranchRuleResourceModel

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
			"Unable to read repository branch rule",
			fmt.Sprintf(
				"Repository %s not found (or not visible to the configured token). Refusing to drop the branch rule from state.",
				data.Repository.ValueString(),
			),
		)
		return
	}
	owner, repo := rep.Owner.UserName, rep.Name

	tflog.Info(ctx, "Read repository branch rule", map[string]any{
		"owner":   owner,
		"repo":    repo,
		"pattern": data.ProtectedBranchPattern.ValueString(),
	})

	bp, res, err := r.client.GetBranchProtection(owner, repo, data.ProtectedBranchPattern.ValueString())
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
					"Unable to read repository branch rule",
					fmt.Sprintf(
						"Branch protection for repository %q returned 404, but the repository itself is not visible. "+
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
			"Unable to read repository branch rule",
			msg,
		)

		return
	}

	data.from(bp, rep)

	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Update updates the resource and sets the updated Terraform state on success.
func (r *repositoryBranchRuleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	defer un(trace(ctx, "Update repository branch rule resource"))

	var data repositoryBranchRuleResourceModel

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

	tflog.Info(ctx, "Update repository branch rule", map[string]any{
		"owner":   owner,
		"repo":    repo,
		"pattern": data.ProtectedBranchPattern.ValueString(),
	})

	opts, err := data.toEditOption(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to build edit options", err.Error())
		return
	}

	bp, res, err := r.client.EditBranchProtection(owner, repo, data.ProtectedBranchPattern.ValueString(), opts)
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
					"Repository branch rule for %s/%s pattern %s forbidden: %s",
					owner, repo, data.ProtectedBranchPattern.ValueString(), err,
				)
			case 404:
				msg = fmt.Sprintf(
					"Repository branch rule for %s/%s pattern %s not found: %s",
					owner, repo, data.ProtectedBranchPattern.ValueString(), err,
				)
			case 422:
				msg = fmt.Sprintf("Input validation error: %s", err)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to update repository branch rule", msg)

		return
	}

	// Check against the plan before overwriting it with the API response.
	// Returning an error makes Terraform skip its consistency check, while
	// the state below still records what Forgejo actually saved.
	data.checkDroppedAllowlists(ctx, bp, &resp.Diagnostics)
	data.from(bp, rep)

	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// Delete deletes the resource and removes the Terraform state on success.
func (r *repositoryBranchRuleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	defer un(trace(ctx, "Delete repository branch rule resource"))

	var data repositoryBranchRuleResourceModel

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
		// The repository is gone, and the branch rule with it
		return
	}
	owner, repo := rep.Owner.UserName, rep.Name

	tflog.Info(ctx, "Delete repository branch rule", map[string]any{
		"owner":   owner,
		"repo":    repo,
		"pattern": data.ProtectedBranchPattern.ValueString(),
	})

	res, err := r.client.DeleteBranchProtection(owner, repo, data.ProtectedBranchPattern.ValueString())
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
					"Repository branch rule for %s/%s pattern %s forbidden: %s",
					owner, repo, data.ProtectedBranchPattern.ValueString(), err,
				)
			case 404:
				msg = fmt.Sprintf(
					"Repository branch rule for %s/%s pattern %s not found: %s",
					owner, repo, data.ProtectedBranchPattern.ValueString(), err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to delete repository branch rule", msg)

		return
	}
}

// ImportState is called when importing an existing resource.
// The import ID format is: owner:repo:protected_branch_pattern
// Example: terraform import forgejo_repository_branch_rule.main my-org:my-repo:main.
func (r *repositoryBranchRuleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	defer un(trace(ctx, "Import repository branch rule resource"))

	parts := strings.SplitN(req.ID, ":", 3)
	if len(parts) != 3 {
		resp.Diagnostics.AddError(
			"Invalid import ID",
			fmt.Sprintf("Expected format: owner:repo:protected_branch_pattern, got: %s", req.ID),
		)
		return
	}

	owner := parts[0]
	repo := parts[1]
	pattern := parts[2]

	tflog.Info(ctx, "Importing repository branch rule", map[string]any{
		"owner":   owner,
		"repo":    repo,
		"pattern": pattern,
	})

	bp, res, err := r.client.GetBranchProtection(owner, repo, pattern)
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
					"Repository branch rule for %s/%s pattern %s not found: %s",
					owner, repo, pattern, err,
				)
			default:
				msg = fmt.Sprintf("Unknown error: %s", err)
			}
		}
		resp.Diagnostics.AddError("Unable to import repository branch rule", msg)

		return
	}

	rep, diags := plannedRepository(ctx, r.client, types.StringValue(fmt.Sprintf("%s/%s", owner, repo)), types.Int64Null())
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var data repositoryBranchRuleResourceModel
	data.from(bp, rep)

	diags = resp.State.Set(ctx, &data)
	resp.Diagnostics.Append(diags...)
}

// NewRepositoryBranchRuleResource is a helper function to simplify the provider implementation.
func NewRepositoryBranchRuleResource() resource.Resource {
	return &repositoryBranchRuleResource{}
}
