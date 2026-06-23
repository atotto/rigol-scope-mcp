package driver

import "testing"

func floatPtr(v float64) *float64 { return &v }

func TestDriverFor_DS1000Z(t *testing.T) {
	cases := []string{
		"RIGOL TECHNOLOGIES,DS1054Z,DS1ZA000000000,00.04.04",
		"RIGOL TECHNOLOGIES,DS1104Z,DS1ZA000000001,00.04.04",
		"RIGOL TECHNOLOGIES,MSO1054Z,MSO1ZA000000000,00.04.04",
	}
	for _, idn := range cases {
		d, err := DriverFor(idn)
		if err != nil {
			t.Errorf("DriverFor(%q): %v", idn, err)
			continue
		}
		if d.Name() != "DS1000Z" {
			t.Errorf("DriverFor(%q): want DS1000Z, got %s", idn, d.Name())
		}
	}
}

func TestDriverFor_DHO(t *testing.T) {
	cases := []string{
		"RIGOL TECHNOLOGIES,DHO924S,DHO924S000000000,00.01.03",
		"RIGOL TECHNOLOGIES,DHO914S,DHO914S000000001,00.01.01",
		// MHO series shares the DHO dialect.
		"RIGOL TECHNOLOGIES,MHO98,MHO9A274401213,00.01.00",
		"RIGOL TECHNOLOGIES,MHO914,MHO9A000000000,00.01.00",
	}
	for _, idn := range cases {
		d, err := DriverFor(idn)
		if err != nil {
			t.Errorf("DriverFor(%q): %v", idn, err)
			continue
		}
		if d.Name() != "DHO" {
			t.Errorf("DriverFor(%q): want DHO, got %s", idn, d.Name())
		}
	}
}

func TestDriverFor_Unknown(t *testing.T) {
	_, err := DriverFor("TEKTRONIX,TBS1052B,C000000,CF:91.1CT")
	if err == nil {
		t.Error("expected error for unknown instrument")
	}
}

func TestDS1000Z_ResolveTwoSourceItem(t *testing.T) {
	d := &DS1000ZDriver{}
	for _, item := range []string{"RDELAY", "fdelay", "RPHASE", "FPHASE"} {
		got, err := d.ResolveTwoSourceItem(item)
		if err != nil {
			t.Errorf("ResolveTwoSourceItem(%q): %v", item, err)
		}
		if len(got) == 0 {
			t.Errorf("ResolveTwoSourceItem(%q): empty result", item)
		}
	}
	if _, err := d.ResolveTwoSourceItem("RRDELAY"); err == nil {
		t.Error("DS1000Z should reject DHO-only item RRDELAY")
	}
}

func TestDHO_ResolveTwoSourceItem_Aliases(t *testing.T) {
	d := &DHODriver{}
	cases := map[string]string{
		"RDELAY": "RRDELAY",
		"FDELAY": "FFDELAY",
		"RPHASE": "RRPHASE",
		"FPHASE": "FFPHASE",
	}
	for input, want := range cases {
		got, err := d.ResolveTwoSourceItem(input)
		if err != nil {
			t.Errorf("ResolveTwoSourceItem(%q): %v", input, err)
		}
		if got != want {
			t.Errorf("ResolveTwoSourceItem(%q): got %q, want %q", input, got, want)
		}
	}
}

func TestAllTwoSourceItems(t *testing.T) {
	// DS1000Z items
	for _, item := range []string{"RDELAY", "FDELAY", "RPHASE", "FPHASE"} {
		if _, ok := AllTwoSourceItems[item]; !ok {
			t.Errorf("AllTwoSourceItems missing %q", item)
		}
	}
	// DHO items
	for _, item := range []string{"RRDELAY", "RFDELAY", "FRDELAY", "FFDELAY"} {
		if _, ok := AllTwoSourceItems[item]; !ok {
			t.Errorf("AllTwoSourceItems missing %q", item)
		}
	}
}

func TestMathRouting(t *testing.T) {
	ds := &DS1000ZDriver{}
	if ds.MathPrefix() != ":MATH" {
		t.Errorf("DS1000Z MathPrefix = %q, want :MATH", ds.MathPrefix())
	}
	if !ds.HasFFTSplit() {
		t.Error("DS1000Z should report FFT split support")
	}
	if !ds.MathDisplayWriteOnly() {
		t.Error("DS1000Z math display changes should be write-only")
	}
	dho := &DHODriver{}
	if dho.MathPrefix() != ":MATH1" {
		t.Errorf("DHO MathPrefix = %q, want :MATH1", dho.MathPrefix())
	}
	if dho.HasFFTSplit() {
		t.Error("DHO/MHO have no FFT split command")
	}
	if dho.MathDisplayWriteOnly() {
		t.Error("DHO/MHO math display changes should allow readback")
	}
}

func TestHasCapability_StaticCases(t *testing.T) {
	// DS1000Z reports no optional capability and never touches the client.
	ds := &DS1000ZDriver{}
	for _, cap := range []Capability{CapAcquireBits, CapImpedance50, CapBode, CapAFG, CapDVM, CapHistogram, CapFFTSearch} {
		ok, err := ds.HasCapability(nil, cap)
		if err != nil {
			t.Errorf("DS1000Z HasCapability(%s): %v", cap, err)
		}
		if ok {
			t.Errorf("DS1000Z should not report capability %s", cap)
		}
	}

	// DHO reports standard (non-option) capabilities without querying the client.
	dho := &DHODriver{}
	for _, cap := range []Capability{CapAcquireBits, CapImpedance50, CapDVM, CapHistogram, CapFFTSearch} {
		ok, err := dho.HasCapability(nil, cap)
		if err != nil {
			t.Errorf("DHO HasCapability(%s): %v", cap, err)
		}
		if !ok {
			t.Errorf("DHO should report standard capability %s", cap)
		}
	}
}

func TestDS1000ZValidateChannelConfig(t *testing.T) {
	d := &DS1000ZDriver{}
	tests := []struct {
		name    string
		probe   float64
		scale   float64
		offset  *float64
		wantErr bool
	}{
		{name: "10X minimum", probe: 10, scale: 0.01},
		{name: "10X below minimum", probe: 10, scale: 0.005, wantErr: true},
		{name: "1X minimum", probe: 1, scale: 0.001},
		{name: "invalid probe", probe: 3, scale: 0.01, wantErr: true},
		{name: "offset in range", probe: 10, scale: 0.01, offset: floatPtr(-0.057)},
		{name: "offset out of range", probe: 10, scale: 0.01, offset: floatPtr(21), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := d.ValidateChannelConfig(tt.probe, tt.scale, tt.offset)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidateChannelConfig() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestDS1000ZValidateTriggerLevel(t *testing.T) {
	d := &DS1000ZDriver{}
	for _, tt := range []struct {
		name    string
		level   float64
		wantErr bool
	}{
		{name: "inside", level: 0.06},
		{name: "lower boundary", level: 0.007, wantErr: true},
		{name: "upper boundary", level: 0.107, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := d.ValidateTriggerLevel(tt.level, 0.01, -0.057)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidateTriggerLevel() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
