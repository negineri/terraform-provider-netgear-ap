package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/negineri/terraform-provider-netgear-ap/internal/client"
)

const systemID = "system"

var (
	_ resource.Resource                = &systemResource{}
	_ resource.ResourceWithConfigure   = &systemResource{}
	_ resource.ResourceWithImportState = &systemResource{}
)

// NewSystemResource returns the netgear_system resource.
func NewSystemResource() resource.Resource {
	return &systemResource{}
}

type systemResource struct {
	client *client.Client
}

type systemModel struct {
	ID   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
}

func (r *systemResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_system"
}

func (r *systemResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages the name of the access point. There is one configuration per device, so declare this resource " +
			"only once. Destroying this resource leaves the device unchanged.\n\nChanging the name restarts the wireless services of the " +
			"device, which can briefly disconnect the clients.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Always `system`.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "AP name: 1-15 letters, digits or hyphens, with at least one letter and no hyphen at the beginning or end. " +
					"This is the \"AP Name\" of the web UI, not the host name of the operating system that appears in the log.",
				Required:   true,
				Validators: []validator.String{systemNameValidator{}},
			},
		},
	}
}

// systemNameValidator checks that a string is a valid AP name.
type systemNameValidator struct{}

func (systemNameValidator) Description(context.Context) string {
	return "value must be a valid AP name"
}

func (v systemNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (systemNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if err := client.ValidateSystemName(req.ConfigValue.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid AP name", fmt.Sprintf("%s, got %q.", err, req.ConfigValue.ValueString()))
	}
}

func (r *systemResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("expected *client.Client, got %T", req.ProviderData))
		return
	}
	r.client = c
}

func (r *systemResource) write(ctx context.Context, plan *systemModel, diags *diag.Diagnostics) {
	cur, err := r.client.GetSystemName(ctx)
	if err != nil {
		diags.AddError("Unable to read the AP name", err.Error())
		return
	}
	if name := plan.Name.ValueString(); name != cur {
		// UpdateSystemName verifies that the device saved the name.
		if err := r.client.UpdateSystemName(ctx, name); err != nil {
			diags.AddError("Unable to update the AP name", err.Error())
			return
		}
	}
	plan.ID = types.StringValue(systemID)
}

func (r *systemResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan systemModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.write(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *systemResource) Read(ctx context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	name, err := r.client.GetSystemName(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read the AP name", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &systemModel{ID: types.StringValue(systemID), Name: types.StringValue(name)})...)
}

func (r *systemResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan systemModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.write(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *systemResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
	// The AP always has a name; it is left as it is.
}

func (r *systemResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID != systemID {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("the import ID must be %q, got %q", systemID, req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}
