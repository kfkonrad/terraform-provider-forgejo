package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"codeberg.org/mvdkleijn/forgejo-sdk/forgejo/v4"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// Resources that live inside a repository or an organization reference their
// parent by name (`repository = "owner/repo"`, `organization = "org"`), which
// is what users see in the UI and what imports are written with. Names change
// when the parent is renamed or transferred, so each of these resources also
// keeps the numeric ID of its parent in state (`repository_id`,
// `organization_id`). The ID is never configured; it only tells a renamed
// parent (same ID, update in place) from a different one (replace).

const (
	repositoryRefDescription   = "Repository the resource belongs to, in the format `owner/repo`. Renaming or transferring the repository does not replace the resource; pointing it at a different repository does."
	repositoryIDDescription    = "Numeric identifier of the repository. Used to tell a renamed repository from a different one."
	organizationRefDescription = "Name of the organization the resource belongs to. Renaming the organization does not replace the resource; pointing it at a different organization does."
	organizationIDDescription  = "Numeric identifier of the organization. Used to tell a renamed organization from a different one."
)

// splitRepositoryName splits a repository reference of the form `owner/repo`.
func splitRepositoryName(fullName string) (string, string, error) {
	parts := strings.Split(fullName, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("repository must be in format 'owner/repo', got: %s", fullName)
	}

	return parts[0], parts[1], nil
}

// lookupErrorMessage turns a failed lookup into a diagnostic detail.
func lookupErrorMessage(kind, name string, res *forgejo.Response, err error) string {
	if res == nil {
		return fmt.Sprintf("Unknown error with nil response: %s", err)
	}

	switch res.StatusCode {
	case 403:
		return fmt.Sprintf("%s '%s' forbidden: %s", kind, name, err)
	case 404:
		return fmt.Sprintf("%s '%s' not found: %s", kind, name, err)
	default:
		return fmt.Sprintf("Unknown error: %s", err)
	}
}

// isNotFound reports whether a failed API call was answered with 404.
func isNotFound(res *forgejo.Response, err error) bool {
	return err != nil && res != nil && res.StatusCode == 404
}

// plannedRepository returns the repository named by the plan, for use in
// Create and Update. If the resource already belongs to a repository (id is
// known), the named repository has to be that same repository: a changed name
// is only applied in place on the assumption that the repository was renamed.
func plannedRepository(ctx context.Context, client *forgejo.Client, fullName types.String, id types.Int64) (*forgejo.Repository, diag.Diagnostics) {
	var diags diag.Diagnostics

	owner, name, err := splitRepositoryName(fullName.ValueString())
	if err != nil {
		diags.AddAttributeError(path.Root("repository"), "Invalid repository", err.Error())

		return nil, diags
	}

	tflog.Info(ctx, "Get repository by name", map[string]any{
		"owner": owner,
		"name":  name,
	})

	rep, res, err := client.GetRepo(owner, name)
	if err != nil {
		diags.AddError("Unable to get repository by name", lookupErrorMessage("Repository", fullName.ValueString(), res, err))

		return nil, diags
	}

	if !id.IsNull() && !id.IsUnknown() && rep.ID != id.ValueInt64() {
		diags.AddAttributeError(
			path.Root("repository"),
			"Repository is a different repository",
			fmt.Sprintf(
				"The resource belongs to the repository with ID %d, but '%s' is the repository with ID %d. "+
					"A changed repository name is applied in place only if the repository was renamed or transferred. "+
					"To move the resource to a different repository, replace it (`-replace=ADDRESS`).",
				id.ValueInt64(),
				fullName.ValueString(),
				rep.ID,
			),
		)

		return nil, diags
	}

	return rep, diags
}

// currentRepository returns the repository a resource in state belongs to,
// for use in Read and Delete. It is looked up by ID where the ID is known, so
// that a repository renamed outside of Terraform is still found. The returned
// boolean is false if the repository no longer exists.
func currentRepository(ctx context.Context, client *forgejo.Client, fullName types.String, id types.Int64) (*forgejo.Repository, bool, diag.Diagnostics) {
	var (
		diags diag.Diagnostics
		rep   *forgejo.Repository
		res   *forgejo.Response
		err   error
	)

	if !id.IsNull() && !id.IsUnknown() {
		tflog.Info(ctx, "Get repository by id", map[string]any{
			"id": id.ValueInt64(),
		})

		rep, res, err = client.GetRepoByID(id.ValueInt64())
	} else {
		var owner, name string

		owner, name, err = splitRepositoryName(fullName.ValueString())
		if err != nil {
			diags.AddAttributeError(path.Root("repository"), "Invalid repository", err.Error())

			return nil, false, diags
		}

		tflog.Info(ctx, "Get repository by name", map[string]any{
			"owner": owner,
			"name":  name,
		})

		rep, res, err = client.GetRepo(owner, name)
	}

	if isNotFound(res, err) {
		return nil, false, diags
	}
	if err != nil {
		diags.AddError("Unable to get repository", lookupErrorMessage("Repository", fullName.ValueString(), res, err))

		return nil, false, diags
	}

	return rep, true, diags
}

// repositoryRefValue returns the value to keep in state for the `repository`
// attribute. The value from prior state or plan is kept as long as it still
// names the repository, so that a difference in case alone does not show up
// as a change.
func repositoryRefValue(prior types.String, rep *forgejo.Repository) types.String {
	if !prior.IsNull() && !prior.IsUnknown() && strings.EqualFold(prior.ValueString(), rep.FullName) {
		return prior
	}

	return types.StringValue(rep.FullName)
}

// plannedOrganization is the organization counterpart of plannedRepository.
func plannedOrganization(ctx context.Context, client *forgejo.Client, name types.String, id types.Int64) (*forgejo.Organization, diag.Diagnostics) {
	var diags diag.Diagnostics

	tflog.Info(ctx, "Get organization by name", map[string]any{
		"name": name.ValueString(),
	})

	org, res, err := client.GetOrg(name.ValueString())
	if err != nil {
		diags.AddError("Unable to get organization by name", lookupErrorMessage("Organization", name.ValueString(), res, err))

		return nil, diags
	}

	if !id.IsNull() && !id.IsUnknown() && org.ID != id.ValueInt64() {
		diags.AddAttributeError(
			path.Root("organization"),
			"Organization is a different organization",
			fmt.Sprintf(
				"The resource belongs to the organization with ID %d, but '%s' is the organization with ID %d. "+
					"A changed organization name is applied in place only if the organization was renamed. "+
					"To move the resource to a different organization, replace it (`-replace=ADDRESS`).",
				id.ValueInt64(),
				name.ValueString(),
				org.ID,
			),
		)

		return nil, diags
	}

	return org, diags
}

// modifyPlanParentRef decides what a changed parent reference means. attr is
// the name attribute (`repository` or `organization`), idAttr the computed ID
// attribute, and lookup returns the ID and canonical name of the parent that
// currently has the planned name.
//
//   - The planned name belongs to the parent the resource is already in: the
//     parent was renamed, update in place.
//   - It belongs to a different parent: replace.
//   - It does not exist yet: assume the parent is renamed in this same apply
//     and update in place. Update verifies the assumption.
//   - It is unknown: the parent itself is being created, replace.
//
// derived names computed string attributes whose value contains the name of
// the parent (URLs, mostly). They are planned as unknown when the name
// changes, overriding any UseStateForUnknown plan modifier.
func modifyPlanParentRef(
	ctx context.Context,
	req resource.ModifyPlanRequest,
	resp *resource.ModifyPlanResponse,
	attr, idAttr string,
	lookup func(name string) (int64, string, *forgejo.Response, error),
	derived []string,
) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		// Create or destroy
		return
	}

	var (
		planName  types.String
		stateName types.String
		stateID   types.Int64
	)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root(attr), &planName)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root(attr), &stateName)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root(idAttr), &stateID)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if planName.Equal(stateName) {
		return
	}

	for _, name := range derived {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root(name), types.StringUnknown())...)
	}

	if planName.IsUnknown() || stateID.IsNull() {
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root(attr))

		return
	}

	id, canonical, res, err := lookup(planName.ValueString())
	switch {
	case isNotFound(res, err):
		tflog.Info(ctx, "Parent not found by its planned name, assuming it is renamed in this apply", map[string]any{
			attr: planName.ValueString(),
		})
	case err != nil:
		resp.Diagnostics.AddAttributeError(
			path.Root(attr),
			fmt.Sprintf("Unable to look up %s", attr),
			lookupErrorMessage(attr, planName.ValueString(), res, err),
		)
	case id != stateID.ValueInt64():
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root(attr))
	case !strings.EqualFold(canonical, planName.ValueString()):
		// Forgejo redirects former names to the current one
		resp.Diagnostics.AddAttributeError(
			path.Root(attr),
			fmt.Sprintf("Outdated %s name", attr),
			fmt.Sprintf("'%s' is a former name of '%s'. Use the current name.", planName.ValueString(), canonical),
		)
	}
}

// modifyPlanRepositoryRef applies modifyPlanParentRef to `repository`.
func modifyPlanRepositoryRef(ctx context.Context, client *forgejo.Client, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse, derived ...string) {
	if client == nil {
		return
	}

	modifyPlanParentRef(ctx, req, resp, "repository", "repository_id", func(fullName string) (int64, string, *forgejo.Response, error) {
		owner, name, err := splitRepositoryName(fullName)
		if err != nil {
			return 0, "", nil, err
		}

		rep, res, err := client.GetRepo(owner, name)
		if err != nil {
			return 0, "", res, err
		}

		return rep.ID, rep.FullName, res, nil
	}, derived)
}

// modifyPlanOrganizationRef applies modifyPlanParentRef to `organization`.
func modifyPlanOrganizationRef(ctx context.Context, client *forgejo.Client, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if client == nil {
		return
	}

	modifyPlanParentRef(ctx, req, resp, "organization", "organization_id", func(name string) (int64, string, *forgejo.Response, error) {
		org, res, err := client.GetOrg(name)
		if err != nil {
			return 0, "", res, err
		}

		return org.ID, org.UserName, res, nil
	}, nil)
}

// upgradeParentRefState returns the state upgrader from schema version 0,
// which stored only one of the name and the ID of the parent, to version 1,
// which stores both. fill receives the decoded prior state and adds the
// missing attribute.
//
// Upgrading works on the raw JSON state so that the resources do not have to
// carry a copy of their previous schema: apart from the added attribute the
// state is unchanged. If the missing value cannot be looked up (the provider
// is not configured while upgrading, or the parent is gone) it is left null
// and the next Read fills it in.
func upgradeParentRefState(fill func(ctx context.Context, state map[string]any)) resource.StateUpgrader {
	return resource.StateUpgrader{
		StateUpgrader: func(ctx context.Context, req resource.UpgradeStateRequest, resp *resource.UpgradeStateResponse) {
			if req.RawState == nil || req.RawState.JSON == nil {
				resp.Diagnostics.AddError("Unable to upgrade state", "Prior state is not available as JSON.")

				return
			}

			var state map[string]any

			dec := json.NewDecoder(strings.NewReader(string(req.RawState.JSON)))
			dec.UseNumber()
			if err := dec.Decode(&state); err != nil {
				resp.Diagnostics.AddError("Unable to upgrade state", fmt.Sprintf("Prior state is not valid JSON: %s", err))

				return
			}

			fill(ctx, state)

			out, err := json.Marshal(state)
			if err != nil {
				resp.Diagnostics.AddError("Unable to upgrade state", fmt.Sprintf("Upgraded state cannot be encoded: %s", err))

				return
			}

			resp.DynamicValue = &tfprotov6.DynamicValue{JSON: out}
		},
	}
}

// fillRepositoryID adds `repository_id` to a state that has `repository`.
func fillRepositoryID(client *forgejo.Client) func(context.Context, map[string]any) {
	return func(ctx context.Context, state map[string]any) {
		state["repository_id"] = nil

		fullName, ok := state["repository"].(string)
		if !ok || client == nil {
			return
		}

		owner, name, err := splitRepositoryName(fullName)
		if err != nil {
			return
		}

		rep, _, err := client.GetRepo(owner, name)
		if err != nil {
			tflog.Warn(ctx, "Unable to look up repository while upgrading state", map[string]any{
				"repository": fullName,
				"error":      err.Error(),
			})

			return
		}

		state["repository_id"] = rep.ID
	}
}

// fillRepositoryName adds `repository` to a state that has `repository_id`.
func fillRepositoryName(client *forgejo.Client) func(context.Context, map[string]any) {
	return func(ctx context.Context, state map[string]any) {
		state["repository"] = nil

		number, ok := state["repository_id"].(json.Number)
		if !ok || client == nil {
			return
		}

		id, err := number.Int64()
		if err != nil {
			return
		}

		rep, _, err := client.GetRepoByID(id)
		if err != nil {
			tflog.Warn(ctx, "Unable to look up repository while upgrading state", map[string]any{
				"repository_id": id,
				"error":         err.Error(),
			})

			return
		}

		state["repository"] = rep.FullName
	}
}

// fillOrganizationID adds `organization_id` to a state that has `organization`.
func fillOrganizationID(client *forgejo.Client) func(context.Context, map[string]any) {
	return func(ctx context.Context, state map[string]any) {
		state["organization_id"] = nil

		name, ok := state["organization"].(string)
		if !ok || client == nil {
			return
		}

		org, _, err := client.GetOrg(name)
		if err != nil {
			tflog.Warn(ctx, "Unable to look up organization while upgrading state", map[string]any{
				"organization": name,
				"error":        err.Error(),
			})

			return
		}

		state["organization_id"] = org.ID
	}
}
