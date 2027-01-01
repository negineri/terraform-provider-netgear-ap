package provider

import (
	"context"
	"fmt"
	"net/netip"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/negineri/terraform-provider-netgear-ap/internal/client"
)

const syslogID = "syslog"

var (
	_ resource.Resource                = &syslogResource{}
	_ resource.ResourceWithConfigure   = &syslogResource{}
	_ resource.ResourceWithImportState = &syslogResource{}
)

// NewSyslogResource returns the netgear_syslog resource.
func NewSyslogResource() resource.Resource {
	return &syslogResource{}
}

type syslogResource struct {
	client *client.Client
}

type syslogModel struct {
	ID               types.String `tfsdk:"id"`
	Enabled          types.Bool   `tfsdk:"enabled"`
	Level            types.String `tfsdk:"level"`
	RemoteEnabled    types.Bool   `tfsdk:"remote_enabled"`
	RemoteTrafficLog types.Bool   `tfsdk:"remote_traffic_log"`
	RemoteServer     types.String `tfsdk:"remote_server"`
	RemotePort       types.Int64  `tfsdk:"remote_port"`
}

func (r *syslogResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_syslog"
}

func (r *syslogResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	flag := func(desc string) schema.BoolAttribute {
		return schema.BoolAttribute{
			MarkdownDescription: desc, Optional: true, Computed: true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		}
	}
	const needsRemote = " Can only be changed while `remote_enabled` is `true`."

	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages the system log settings of the access point. There is one configuration per device, so declare this " +
			"resource only once. Attributes that are not set keep the current value of the device. Destroying this resource leaves the " +
			"device unchanged.\n\nChanging the settings restarts services of the device and clears the log stored on it.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Always `syslog`.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"enabled": flag("Enable the system log."),
			"level": schema.StringAttribute{
				MarkdownDescription: "Log level: `" + strings.Join(client.SyslogLevels, "`, `") + "`. Can only be changed while `enabled` is `true`.",
				Optional:            true,
				Computed:            true,
				Validators:          []validator.String{stringvalidator.OneOf(client.SyslogLevels...)},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"remote_enabled":     flag("Send the log to a remote syslog server over UDP. Requires `remote_server`, unless the device already has one."),
			"remote_traffic_log": flag("Also send the traffic log to the remote syslog server." + needsRemote),
			"remote_server": schema.StringAttribute{
				MarkdownDescription: "IPv4 address of the remote syslog server." + needsRemote,
				Optional:            true,
				Computed:            true,
				Validators:          []validator.String{ipv4Validator{}},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"remote_port": schema.Int64Attribute{
				MarkdownDescription: "UDP port of the remote syslog server (`1`-`65535`)." + needsRemote,
				Optional:            true,
				Computed:            true,
				Validators:          []validator.Int64{int64validator.Between(1, 65535)},
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
		},
	}
}

// ipv4Validator checks that a string is an IPv4 address.
type ipv4Validator struct{}

func (ipv4Validator) Description(context.Context) string { return "value must be an IPv4 address" }

func (v ipv4Validator) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (v ipv4Validator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if ip, err := netip.ParseAddr(req.ConfigValue.ValueString()); err != nil || !ip.Is4() {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid IPv4 address",
			fmt.Sprintf("%s, got %q.", v.Description(ctx), req.ConfigValue.ValueString()))
	}
}

func (r *syslogResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (m *syslogModel) fromClient(s *client.Syslog) {
	m.ID = types.StringValue(syslogID)
	m.Enabled = types.BoolValue(s.Enabled)
	m.Level = types.StringValue(s.Level)
	m.RemoteEnabled = types.BoolValue(s.RemoteEnabled)
	m.RemoteTrafficLog = types.BoolValue(s.RemoteTrafficLog)
	m.RemoteServer = types.StringValue(s.RemoteServer)
	m.RemotePort = types.Int64Value(s.RemotePort)
}

// merge overlays the known values of the plan onto the current settings.
func (m *syslogModel) merge(cur *client.Syslog) diag.Diagnostics {
	var diags diag.Diagnostics
	known := func(v attr.Value) bool { return !v.IsNull() && !v.IsUnknown() }
	before := *cur
	if known(m.Enabled) {
		cur.Enabled = m.Enabled.ValueBool()
	}
	if known(m.Level) {
		cur.Level = m.Level.ValueString()
	}
	if known(m.RemoteEnabled) {
		cur.RemoteEnabled = m.RemoteEnabled.ValueBool()
	}
	if known(m.RemoteTrafficLog) {
		cur.RemoteTrafficLog = m.RemoteTrafficLog.ValueBool()
	}
	if known(m.RemoteServer) {
		cur.RemoteServer = m.RemoteServer.ValueString()
	}
	if known(m.RemotePort) {
		cur.RemotePort = m.RemotePort.ValueInt64()
	}

	// The device ignores these values while the feature they belong to is off.
	ignored := func(name, feature string, old any) {
		diags.AddAttributeError(path.Root(name), "Attribute cannot be changed",
			fmt.Sprintf("The device does not save %s while %s is false. Remove %s from the configuration, set it to the current value (%v), or set %s to true.",
				name, feature, name, old, feature))
	}
	if !cur.Enabled && cur.Level != before.Level {
		ignored("level", "enabled", before.Level)
	}
	if !cur.RemoteEnabled {
		if cur.RemoteTrafficLog != before.RemoteTrafficLog {
			ignored("remote_traffic_log", "remote_enabled", before.RemoteTrafficLog)
		}
		if cur.RemoteServer != before.RemoteServer {
			ignored("remote_server", "remote_enabled", before.RemoteServer)
		}
		if cur.RemotePort != before.RemotePort {
			ignored("remote_port", "remote_enabled", before.RemotePort)
		}
	}
	if cur.RemoteEnabled && cur.RemoteServer == "0.0.0.0" {
		diags.AddAttributeError(path.Root("remote_server"), "Missing remote syslog server",
			"Set remote_server to the address of the syslog server when remote_enabled is true.")
	}
	return diags
}

func (r *syslogResource) write(ctx context.Context, plan *syslogModel, diags *diag.Diagnostics) {
	cur, err := r.client.GetSyslog(ctx)
	if err != nil {
		diags.AddError("Unable to read syslog settings", err.Error())
		return
	}
	before := *cur
	diags.Append(plan.merge(cur)...)
	if diags.HasError() {
		return
	}
	if *cur != before {
		// UpdateSyslog verifies that the device saved the settings.
		if err := r.client.UpdateSyslog(ctx, cur); err != nil {
			diags.AddError("Unable to update syslog settings", err.Error())
			return
		}
	}
	plan.fromClient(cur)
}

func (r *syslogResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan syslogModel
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

func (r *syslogResource) Read(ctx context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	cur, err := r.client.GetSyslog(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read syslog settings", err.Error())
		return
	}
	var state syslogModel
	state.fromClient(cur)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *syslogResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan syslogModel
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

func (r *syslogResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
	// The settings always exist; they are left as they are.
}

func (r *syslogResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID != syslogID {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("the import ID must be %q, got %q", syslogID, req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}
