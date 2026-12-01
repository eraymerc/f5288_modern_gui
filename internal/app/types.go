package app

// JSON types of docs/api_contract.md (field names must match exactly).

type DeviceInfo struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"` // "ftdi" | "mock"
	Serial      string `json:"serial"`
	Description string `json:"description"`
}

type ChipInfo struct {
	ChipID    int     `json:"chipId"`
	ChipIDHex string  `json:"chipIdHex"`
	IDClass   int     `json:"idClass"`
	FreqGHz   float64 `json:"freqGHz"`
	BaseRev   int     `json:"baseRev"`
	MetalRev  int     `json:"metalRev"`
	Variant   int     `json:"variant"`
	Address   int     `json:"address"`
	SpiHz     float64 `json:"spiHz"`
	Backend   string  `json:"backend"` // "usbfs" | "d2xx" | "mock"
}

type Status struct {
	Connected         bool        `json:"connected"`
	Device            *DeviceInfo `json:"device"`
	Chip              *ChipInfo   `json:"chip"`
	WritesArmed       bool        `json:"writesArmed"`
	TxAllowed         bool        `json:"txAllowed"`
	ConfirmEveryWrite bool        `json:"confirmEveryWrite"`
}

type FieldDef struct {
	Name   string `json:"name"`
	MSB    int    `json:"msb"`
	LSB    int    `json:"lsb"`
	Access string `json:"access"`
	Desc   string `json:"desc"`
}

type RegDef struct {
	Addr    int        `json:"addr"`
	Name    string     `json:"name"`
	Title   string     `json:"title"`
	Access  string     `json:"access"` // "RW" | "RO" | "WO"
	Default int        `json:"default"`
	Fields  []FieldDef `json:"fields"`
}

type RegValue struct {
	Addr  int    `json:"addr"`
	Value int    `json:"value"`
	OK    bool   `json:"ok"`
	Error string `json:"error"`
}

type WriteClass struct {
	Class   string   `json:"class"` // "read" | "write" | "tx" | "forbidden"
	Reasons []string `json:"reasons"`
}

type WriteResult struct {
	OK    bool       `json:"ok"`
	Class WriteClass `json:"class"`
	Error string     `json:"error"`
}

type ChannelState struct {
	Pol        string  `json:"pol"` // "V" | "H"
	Ch         int     `json:"ch"`
	Mode       string  `json:"mode"`       // "rx" | "tx"
	Enabled    bool    `json:"enabled"`    // the channel's own enable (VLUT/HLUT Vn_EN/Hn_EN, 8.2/8.3)
	PolEnabled bool    `json:"polEnabled"` // CTRL_CFG V_EN / H_EN (8.1)
	PhaseCode  int     `json:"phaseCode"`
	PhaseDeg   float64 `json:"phaseDeg"`
	GainCode   int     `json:"gainCode"`
	GainDb     float64 `json:"gainDb"`
}

type Element struct {
	XMm float64 `json:"xMm"`
	YMm float64 `json:"yMm"`
}

type ArrayConfig struct {
	FreqGHz  float64   `json:"freqGHz"`
	Elements []Element `json:"elements"`
}

type PatternPoint struct {
	ThetaDeg float64 `json:"thetaDeg"`
	DB       float64 `json:"dB"`
}

type SteerPreview struct {
	ThetaDeg         float64        `json:"thetaDeg"`
	PhiDeg           float64        `json:"phiDeg"`
	PhaseCodes       []int          `json:"phaseCodes"`
	PhaseDeg         []float64      `json:"phaseDeg"`
	Pattern          []PatternPoint `json:"pattern"`
	AchievedThetaDeg float64        `json:"achievedThetaDeg"`
}

type Angle struct {
	ThetaDeg float64 `json:"thetaDeg"`
	PhiDeg   float64 `json:"phiDeg"`
}

type LutEntry struct {
	Index      int     `json:"index"`
	ThetaDeg   float64 `json:"thetaDeg"`
	PhiDeg     float64 `json:"phiDeg"`
	PhaseCodes []int   `json:"phaseCodes"`
	GainCodes  []int   `json:"gainCodes"`
}

type SensorRead struct {
	Name  string  `json:"name"`
	Raw   int     `json:"raw"`
	Value float64 `json:"value"`
	Unit  string  `json:"unit"`
	Valid bool    `json:"valid"` // false: UI shows "invalid" + note, not the number
	Note  string  `json:"note"`
}

// TempCal is the single-point temperature calibration (datasheet 5.1):
// T = 0.7715*D + T0, T0 typically -263.
type TempCal struct {
	T0         float64 `json:"t0"`
	Calibrated bool    `json:"calibrated"`
	KnownC     float64 `json:"knownC"`
	Code       int     `json:"code"`
}

type SpiFrame struct {
	Ts      float64 `json:"ts"`
	Dir     string  `json:"dir"` // "tx" | "rx"
	Hex     string  `json:"hex"`
	Mode    string  `json:"mode"`
	Decoded string  `json:"decoded"`
	Class   string  `json:"class"`
	Blocked bool    `json:"blocked"`
}

type ProfileDiffEntry struct {
	Addr    int    `json:"addr"`
	Name    string `json:"name"`
	Current int    `json:"current"`
	Other   int    `json:"other"`
}

type ErrorEvent struct {
	Message string `json:"message"`
}
