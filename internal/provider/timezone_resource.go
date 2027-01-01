package provider

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"

	"github.com/negineri/terraform-provider-netgear-ap/internal/client"
)

const timezoneID = "timezone"

var (
	_ resource.Resource                = &timezoneResource{}
	_ resource.ResourceWithConfigure   = &timezoneResource{}
	_ resource.ResourceWithImportState = &timezoneResource{}

	weekdays = []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}

	dstRuleTypes = map[string]attr.Type{
		"month":   types.Int64Type,
		"week":    types.Int64Type,
		"weekday": types.StringType,
		"hour":    types.Int64Type,
	}
)

// NewTimezoneResource returns the netgear_timezone resource.
func NewTimezoneResource() resource.Resource {
	return &timezoneResource{}
}

type timezoneResource struct {
	client *client.Client
}

type timezoneModel struct {
	ID         types.String `tfsdk:"id"`
	Timezone   types.String `tfsdk:"timezone"`
	DSTEnabled types.Bool   `tfsdk:"daylight_saving_enabled"`
	DSTStart   types.Object `tfsdk:"daylight_saving_start"`
	DSTEnd     types.Object `tfsdk:"daylight_saving_end"`
}

type dstRuleModel struct {
	Month   types.Int64  `tfsdk:"month"`
	Week    types.Int64  `tfsdk:"week"`
	Weekday types.String `tfsdk:"weekday"`
	Hour    types.Int64  `tfsdk:"hour"`
}

func (r *timezoneResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_timezone"
}

func (r *timezoneResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	rule := func(desc string) schema.SingleNestedAttribute {
		return schema.SingleNestedAttribute{
			MarkdownDescription: desc + " Can only be changed while `daylight_saving_enabled` is `true`.",
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.Object{objectplanmodifier.UseStateForUnknown()},
			Attributes: map[string]schema.Attribute{
				"month": schema.Int64Attribute{
					MarkdownDescription: "Month (`1`-`12`).",
					Required:            true,
					Validators:          []validator.Int64{int64validator.Between(1, 12)},
				},
				"week": schema.Int64Attribute{
					MarkdownDescription: "Which occurrence of `weekday` in the month (`1`-`5`).",
					Required:            true,
					Validators:          []validator.Int64{int64validator.Between(1, 5)},
				},
				"weekday": schema.StringAttribute{
					MarkdownDescription: "Day of the week: `" + strings.Join(weekdays, "`, `") + "`.",
					Required:            true,
					Validators:          []validator.String{stringvalidator.OneOf(weekdays...)},
				},
				"hour": schema.Int64Attribute{
					MarkdownDescription: "Hour (`0`-`23`).",
					Required:            true,
					Validators:          []validator.Int64{int64validator.Between(0, 23)},
				},
			},
		}
	}

	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages the time zone of the access point. There is one configuration per device, so declare this " +
			"resource only once. Attributes that are not set keep the current value of the device. Destroying this resource leaves the " +
			"device unchanged.\n\nChanging the settings restarts services of the device. The NTP settings are not managed and keep their value.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Always `timezone`.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"timezone": schema.StringAttribute{
				MarkdownDescription: "Time zone, as shown in the web UI. One of: `" + strings.Join(client.Timezones, "`, `") + "`.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.OneOf(client.Timezones...)},
			},
			"daylight_saving_enabled": schema.BoolAttribute{
				MarkdownDescription: "Enable daylight saving time. Set `daylight_saving_start` and `daylight_saving_end` too, as the device does not know the rules of the time zone.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"daylight_saving_start": rule("When daylight saving time starts."),
			"daylight_saving_end":   rule("When daylight saving time ends."),
		},
	}
}

func (r *timezoneResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func dstRuleObject(r client.DSTRule) types.Object {
	weekday := fmt.Sprint(r.Weekday)
	if r.Weekday >= 0 && r.Weekday < int64(len(weekdays)) {
		weekday = weekdays[r.Weekday]
	}
	return types.ObjectValueMust(dstRuleTypes, map[string]attr.Value{
		"month":   types.Int64Value(r.Month),
		"week":    types.Int64Value(r.Week),
		"weekday": types.StringValue(weekday),
		"hour":    types.Int64Value(r.Hour),
	})
}

func (m *timezoneModel) fromClient(tz *client.Timezone) {
	m.ID = types.StringValue(timezoneID)
	m.Timezone = types.StringValue(tz.Name)
	m.DSTEnabled = types.BoolValue(tz.DSTEnabled)
	m.DSTStart = dstRuleObject(tz.DSTStart)
	m.DSTEnd = dstRuleObject(tz.DSTEnd)
}

// merge overlays the known values of the plan onto the current settings.
func (m *timezoneModel) merge(ctx context.Context, cur *client.Timezone) diag.Diagnostics {
	var diags diag.Diagnostics
	known := func(v attr.Value) bool { return !v.IsNull() && !v.IsUnknown() }
	if known(m.Timezone) {
		cur.Name = m.Timezone.ValueString()
	}
	if known(m.DSTEnabled) {
		cur.DSTEnabled = m.DSTEnabled.ValueBool()
	}
	for _, a := range []struct {
		name string
		v    types.Object
		dst  *client.DSTRule
	}{{"daylight_saving_start", m.DSTStart, &cur.DSTStart}, {"daylight_saving_end", m.DSTEnd, &cur.DSTEnd}} {
		if !known(a.v) {
			continue
		}
		var rm dstRuleModel
		if d := a.v.As(ctx, &rm, basetypes.ObjectAsOptions{}); d.HasError() {
			diags.Append(d...)
			continue
		}
		rule := client.DSTRule{
			Month:   rm.Month.ValueInt64(),
			Week:    rm.Week.ValueInt64(),
			Weekday: int64(slices.Index(weekdays, rm.Weekday.ValueString())),
			Hour:    rm.Hour.ValueInt64(),
		}
		// The device ignores the rules while daylight saving is off.
		if !cur.DSTEnabled && rule != *a.dst {
			diags.AddAttributeError(path.Root(a.name), "Attribute cannot be changed",
				fmt.Sprintf("The device does not save %s while daylight_saving_enabled is false. Remove %s from the configuration or set daylight_saving_enabled to true.",
					a.name, a.name))
			continue
		}
		*a.dst = rule
	}
	return diags
}

func (r *timezoneResource) write(ctx context.Context, plan *timezoneModel, diags *diag.Diagnostics) {
	cur, err := r.client.GetTimezone(ctx)
	if err != nil {
		diags.AddError("Unable to read time zone settings", err.Error())
		return
	}
	before := *cur
	diags.Append(plan.merge(ctx, cur)...)
	if diags.HasError() {
		return
	}
	if *cur != before {
		// UpdateTimezone verifies that the device saved the settings.
		if err := r.client.UpdateTimezone(ctx, cur); err != nil {
			diags.AddError("Unable to update time zone settings", err.Error())
			return
		}
	}
	plan.fromClient(cur)
}

func (r *timezoneResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan timezoneModel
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

func (r *timezoneResource) Read(ctx context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	cur, err := r.client.GetTimezone(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read time zone settings", err.Error())
		return
	}
	var state timezoneModel
	state.fromClient(cur)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *timezoneResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan timezoneModel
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

func (r *timezoneResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
	// The settings always exist; they are left as they are.
}

func (r *timezoneResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID != timezoneID {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("the import ID must be %q, got %q", timezoneID, req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}
