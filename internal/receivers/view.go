package receivers

import "saundo/internal/airplay/device"

// View is the settings-facing row: everything the receiver page renders,
// and no secret — only whether one exists.
type View struct {
	Key         string
	Name        string
	Kind        Kind
	Type        Type
	Address     string
	Model       string
	Online      bool
	Hidden      bool
	Local       bool
	AutoConnect bool
	DelayMS     int
	// Volume is the target's remembered level in percent, filled by the engine.
	Volume float64
	// Channel is the stored stereo side, normalized to stereo, left, or right.
	Channel string
	Stereo  bool
	// Invalid marks a combo whose member now belongs to an official stereo
	// pair; the row is visible but cannot be connected or auto-connected.
	Invalid bool
	// SuccessorKey and SuccessorName name the official pair that took the
	// combo's members, when one pair covers them all. Empty when no single
	// pair does.
	SuccessorKey  string
	SuccessorName string
	// Seen reports a live advertisement this session; a manual row is Online
	// (attemptable) without it, so only Seen may draw an online dot.
	Seen        bool
	PasswordSet bool
	// Device is the merged wire description behind the row, for the
	// subtitle and icons.
	Device device.Device
	// Entry is the row's stored configuration. It carries no secret; the
	// password exists only as the PasswordSet bit.
	Entry Entry
}

// View projects a target onto the settings list.
func (t Target) View(hasPassword bool) View {
	e := t.Entry
	v := View{
		Key:           e.Key,
		Name:          e.DisplayName(),
		Kind:          e.Kind,
		Type:          e.Type,
		Model:         t.Device.Model,
		Online:        t.Device.Online,
		Hidden:        e.Hidden,
		Local:         t.Device.Local,
		AutoConnect:   e.AutoConnect,
		DelayMS:       e.DelayMS,
		Channel:       ParseChannel(e.Channel),
		Stereo:        t.Device.IsStereoGroup() || e.IsGroup(),
		Invalid:       t.Invalid,
		SuccessorKey:  t.SuccessorKey,
		SuccessorName: t.SuccessorName,
		Seen:          t.Seen,
		PasswordSet:   hasPassword,
		Device:        t.Device,
		Entry:         e,
	}
	if e.IsManual() {
		v.Address = e.Host + ":" + PortText(e.Port)
	}
	return v
}

// IsManual reports whether the row is a manually added receiver, which may
// be edited and removed.
func (v View) IsManual() bool { return v.Kind == KindManual }
